package collector

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	_ "modernc.org/sqlite"
)

const minSpoolMaxBytes = 128 * 1024 // 128 KiB floor exceeds empty SQLite WAL schema overhead

// SpoolRecord is a persisted pending observation in the collector's local SQLite WAL spool.
type SpoolRecord struct {
	ID           int64
	SourceSystem string
	Item         ingest.BatchItem
}

// SpoolStats exposes observable offline buffer health and deterministic drop accounting.
type SpoolStats struct {
	PendingCount int64
	DroppedCount int64
	SizeBytes    int64
}

// Spool provides a crash-safe, size-bounded FIFO offline buffer backed by SQLite WAL (ADR 0002).
type Spool struct {
	mu       sync.Mutex
	db       *sql.DB
	dbPath   string
	maxBytes int64
	maxRows  int64
}

// OpenSpool initializes or opens the SQLite WAL spool at dbPath with a hard size/row budget.
func OpenSpool(dbPath string, maxBytes int64) (*Spool, error) {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024 * 1024
	}
	if maxBytes < minSpoolMaxBytes {
		maxBytes = minSpoolMaxBytes
	}
	return openSpoolWithRowCap(dbPath, maxBytes, maxBytes/512)
}

// OpenSpoolWithMaxRows allows explicit row-ceiling configuration (useful for deterministic tests).
func OpenSpoolWithMaxRows(dbPath string, maxBytes, maxRows int64) (*Spool, error) {
	if maxBytes < minSpoolMaxBytes {
		maxBytes = minSpoolMaxBytes
	}
	if maxRows < 1 {
		maxRows = 10
	}
	return openSpoolWithRowCap(dbPath, maxBytes, maxRows)
}

func openSpoolWithRowCap(dbPath string, maxBytes, maxRows int64) (*Spool, error) {
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create spool dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite spool: %w", err)
	}
	db.SetMaxOpenConns(1)

	pragmas := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA synchronous=NORMAL;`,
		`PRAGMA busy_timeout=5000;`,
		`PRAGMA auto_vacuum=INCREMENTAL;`,
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply pragma %s: %w", p, err)
		}
	}

	schema := `
	CREATE TABLE IF NOT EXISTS spool_queue (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source_system TEXT NOT NULL,
		payload_json TEXT NOT NULL,
		enqueued_at_utc TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS spool_meta (
		key TEXT PRIMARY KEY,
		value INTEGER NOT NULL
	);
	INSERT OR IGNORE INTO spool_meta (key, value) VALUES ('dropped_count', 0);
	`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init spool schema: %w", err)
	}

	if maxRows < 10 {
		maxRows = 10
	}

	return &Spool{
		db:       db,
		dbPath:   dbPath,
		maxBytes: maxBytes,
		maxRows:  maxRows,
	}, nil
}

func (s *Spool) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

// Enqueue appends an observation to the local WAL spool and atomically evicts oldest
// entries when the spool exceeds its configured row or byte budget (NFR-007).
func (s *Spool) Enqueue(ctx context.Context, sourceSystem string, item ingest.BatchItem) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("marshal batch item: %w", err)
	}

	// Use a short non-cancellable write context so accepted readings commit cleanly during shutdown.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(writeCtx, nil)
	if err != nil {
		return fmt.Errorf("begin spool enqueue tx: %w", err)
	}
	if _, err := tx.ExecContext(writeCtx,
		`INSERT INTO spool_queue (source_system, payload_json, enqueued_at_utc) VALUES (?, ?, ?)`,
		sourceSystem, string(raw), time.Now().UTC().Format(time.RFC3339Nano),
	); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("insert spool item: %w", err)
	}

	var evicted bool
	evicted, err = s.enforceBoundsTxLocked(writeCtx, tx)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit spool enqueue tx: %w", err)
	}
	if evicted {
		_, _ = s.db.ExecContext(writeCtx, `PRAGMA incremental_vacuum;`)
	}
	return nil
}

func (s *Spool) enforceBoundsTxLocked(ctx context.Context, tx *sql.Tx) (bool, error) {
	var pending int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM spool_queue`).Scan(&pending); err != nil {
		return false, err
	}

	sizeBytes, err := s.sizeBytesTxLocked(ctx, tx)
	if err != nil {
		return false, err
	}

	if pending <= s.maxRows && sizeBytes <= s.maxBytes {
		return false, nil
	}

	evict := pending - s.maxRows
	if evict < 1 {
		evict = pending / 10
		if evict < 1 {
			evict = 1
		}
	}

	res, err := tx.ExecContext(ctx,
		`DELETE FROM spool_queue WHERE id IN (SELECT id FROM spool_queue ORDER BY id ASC LIMIT ?)`,
		evict,
	)
	if err != nil {
		return false, fmt.Errorf("evict oldest spool rows: %w", err)
	}
	deleted, _ := res.RowsAffected()
	if deleted > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE spool_meta SET value = value + ? WHERE key = 'dropped_count'`, deleted); err != nil {
			return false, fmt.Errorf("update dropped_count: %w", err)
		}
		return true, nil
	}
	return false, nil
}

// PeekBatch returns up to limit oldest pending records in FIFO order.
// Corrupt/unmarshalable JSON rows are quarantined (deleted + dropped_count incremented)
// so they can never cause a permanent head-of-line deadlock.
func (s *Spool) PeekBatch(ctx context.Context, limit int) ([]SpoolRecord, error) {
	if limit <= 0 || limit > ingest.MaxBatchSize {
		limit = ingest.MaxBatchSize
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, source_system, payload_json FROM spool_queue ORDER BY id ASC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}

	out := make([]SpoolRecord, 0)
	var corruptIDs []int64
	for rows.Next() {
		var rec SpoolRecord
		var raw string
		if err := rows.Scan(&rec.ID, &rec.SourceSystem, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &rec.Item); err != nil {
			corruptIDs = append(corruptIDs, rec.ID)
			continue
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if len(corruptIDs) > 0 {
		_ = s.quarantineCorruptLocked(ctx, corruptIDs)
	}
	return out, nil
}

func (s *Spool) quarantineCorruptLocked(ctx context.Context, ids []int64) error {
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	q := fmt.Sprintf(`DELETE FROM spool_queue WHERE id IN (%s)`, strings.Join(placeholders, ","))
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE spool_meta SET value = value + ? WHERE key = 'dropped_count'`, len(ids)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Ack deletes successfully delivered records from the local WAL spool and reclaims
// freelist/WAL pages when the queue drains.
func (s *Spool) Ack(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	q := fmt.Sprintf(`DELETE FROM spool_queue WHERE id IN (%s)`, strings.Join(placeholders, ","))
	if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
		return err
	}

	var remaining int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM spool_queue`).Scan(&remaining); err == nil && remaining == 0 {
		_, _ = s.db.ExecContext(ctx, `PRAGMA incremental_vacuum;`)
		_, _ = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE);`)
	}
	return nil
}

// Stats returns pending queue depth, cumulative dropped rows, and current SQLite + WAL byte size.
func (s *Spool) Stats(ctx context.Context) (SpoolStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var st SpoolStats
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM spool_queue`).Scan(&st.PendingCount); err != nil {
		return SpoolStats{}, err
	}
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM spool_meta WHERE key = 'dropped_count'`).Scan(&st.DroppedCount)
	size, err := s.sizeBytesLocked(ctx)
	if err != nil {
		return SpoolStats{}, err
	}
	st.SizeBytes = size
	return st, nil
}

func (s *Spool) sizeBytesLocked(ctx context.Context) (int64, error) {
	var pageCount, pageSize int64
	if err := s.db.QueryRowContext(ctx, `PRAGMA page_count;`).Scan(&pageCount); err != nil {
		return 0, err
	}
	if err := s.db.QueryRowContext(ctx, `PRAGMA page_size;`).Scan(&pageSize); err != nil {
		return 0, err
	}
	return pageCount*pageSize + walFileSize(s.dbPath), nil
}

func (s *Spool) sizeBytesTxLocked(ctx context.Context, tx *sql.Tx) (int64, error) {
	var pageCount, pageSize int64
	if err := tx.QueryRowContext(ctx, `PRAGMA page_count;`).Scan(&pageCount); err != nil {
		return 0, err
	}
	if err := tx.QueryRowContext(ctx, `PRAGMA page_size;`).Scan(&pageSize); err != nil {
		return 0, err
	}
	return pageCount*pageSize + walFileSize(s.dbPath), nil
}

func walFileSize(dbPath string) int64 {
	if dbPath == "" || dbPath == ":memory:" {
		return 0
	}
	if fi, err := os.Stat(dbPath + "-wal"); err == nil {
		return fi.Size()
	}
	return 0
}
