package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository implements Repository backed by PostgreSQL 18.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(ctx context.Context, databaseURL string) (*PostgresRepository, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresRepository{pool: pool}, nil
}

func (p *PostgresRepository) Close() {
	p.pool.Close()
}

func (p *PostgresRepository) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

// Migrate applies embedded SQL migrations once (tracked via schema_migrations)
// and provisions rolling monthly partitions for observations.
func (p *PostgresRepository) Migrate(ctx context.Context) error {
	if _, err := p.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	var sqlFiles []string
	for _, e := range entries {
		if !e.IsDir() && len(e.Name()) > 4 && e.Name()[len(e.Name())-4:] == ".sql" {
			sqlFiles = append(sqlFiles, e.Name())
		}
	}
	sort.Strings(sqlFiles)

	for _, name := range sqlFiles {
		var alreadyApplied bool
		if err := p.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&alreadyApplied); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if alreadyApplied {
			continue
		}

		raw, err := fs.ReadFile(migrations.Files, name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		tx, err := p.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin migration tx %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, string(raw)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`, name); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}

	return p.EnsurePartitions(ctx, time.Now().UTC())
}

// EnsurePartitions provisions previous, current, and next 6 monthly partitions safely.
func (p *PostgresRepository) EnsurePartitions(ctx context.Context, now time.Time) error {
	for offset := -1; offset <= 6; offset++ {
		ts := now.UTC().AddDate(0, offset, 0)
		if _, err := p.pool.Exec(ctx, `SELECT ensure_observations_partition($1)`, ts); err != nil {
			return fmt.Errorf("ensure partition for %s: %w", ts.Format("2006-01"), err)
		}
	}
	return nil
}

func (p *PostgresRepository) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (p *PostgresRepository) CreateUser(ctx context.Context, user auth.User) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO users (id, username, password_hash, role, created_at_utc) VALUES ($1, $2, $3, $4, $5)`,
		user.ID, user.Username, user.PasswordHash, string(user.Role), user.CreatedAtUTC.UTC(),
	)
	return err
}

func (p *PostgresRepository) GetUserByUsername(ctx context.Context, username string) (auth.User, error) {
	var u auth.User
	var role string
	err := p.pool.QueryRow(ctx,
		`SELECT id, username, password_hash, role, created_at_utc FROM users WHERE username = $1`,
		username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &role, &u.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, ErrNotFound
	}
	u.Role = auth.Role(role)
	return u, err
}

func (p *PostgresRepository) GetUserByID(ctx context.Context, id uuid.UUID) (auth.User, error) {
	var u auth.User
	var role string
	err := p.pool.QueryRow(ctx,
		`SELECT id, username, password_hash, role, created_at_utc FROM users WHERE id = $1`,
		id,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &role, &u.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, ErrNotFound
	}
	u.Role = auth.Role(role)
	return u, err
}

func (p *PostgresRepository) CreateSession(ctx context.Context, s auth.Session) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at_utc, created_at_utc) VALUES ($1, $2, $3, $4)`,
		s.TokenHash, s.UserID, s.ExpiresAtUTC.UTC(), s.CreatedAtUTC.UTC(),
	)
	return err
}

func (p *PostgresRepository) GetSession(ctx context.Context, tokenHash string) (auth.Session, error) {
	var s auth.Session
	err := p.pool.QueryRow(ctx,
		`SELECT token_hash, user_id, expires_at_utc, created_at_utc FROM sessions WHERE token_hash = $1`,
		tokenHash,
	).Scan(&s.TokenHash, &s.UserID, &s.ExpiresAtUTC, &s.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Session{}, ErrNotFound
	}
	return s, err
}

func (p *PostgresRepository) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (p *PostgresRepository) CreateCollectorToken(ctx context.Context, t auth.CollectorToken) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO collector_tokens (id, name, token_prefix, token_hash, created_at_utc) VALUES ($1, $2, $3, $4, $5)`,
		t.ID, t.Name, t.TokenPrefix, t.TokenHash, t.CreatedAtUTC.UTC(),
	)
	return err
}

func (p *PostgresRepository) ListCollectorTokens(ctx context.Context) ([]auth.CollectorToken, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, name, token_prefix, token_hash, revoked_at_utc, last_used_at_utc, created_at_utc FROM collector_tokens ORDER BY created_at_utc ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]auth.CollectorToken, 0)
	for rows.Next() {
		var t auth.CollectorToken
		if err := rows.Scan(&t.ID, &t.Name, &t.TokenPrefix, &t.TokenHash, &t.RevokedAtUTC, &t.LastUsedAt, &t.CreatedAtUTC); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) GetActiveCollectorTokenByHash(ctx context.Context, tokenHash string) (auth.CollectorToken, error) {
	var t auth.CollectorToken
	err := p.pool.QueryRow(ctx,
		`SELECT id, name, token_prefix, token_hash, revoked_at_utc, last_used_at_utc, created_at_utc
		 FROM collector_tokens WHERE token_hash = $1 AND revoked_at_utc IS NULL`,
		tokenHash,
	).Scan(&t.ID, &t.Name, &t.TokenPrefix, &t.TokenHash, &t.RevokedAtUTC, &t.LastUsedAt, &t.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.CollectorToken{}, ErrNotFound
	}
	return t, err
}

func (p *PostgresRepository) RevokeCollectorToken(ctx context.Context, id uuid.UUID, revokedAt time.Time) error {
	tag, err := p.pool.Exec(ctx, `UPDATE collector_tokens SET revoked_at_utc = $2 WHERE id = $1`, id, revokedAt.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) TouchCollectorToken(ctx context.Context, id uuid.UUID, usedAt time.Time) error {
	_, err := p.pool.Exec(ctx, `UPDATE collector_tokens SET last_used_at_utc = $2 WHERE id = $1`, id, usedAt.UTC())
	return err
}

func (p *PostgresRepository) CreateKioskToken(ctx context.Context, t auth.KioskToken) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO kiosk_tokens (id, name, token_prefix, token_hash, default_dashboard_id, created_at_utc) VALUES ($1, $2, $3, $4, $5, $6)`,
		t.ID, t.Name, t.TokenPrefix, t.TokenHash, t.DefaultDashboardID, t.CreatedAtUTC.UTC(),
	)
	return err
}

func (p *PostgresRepository) ListKioskTokens(ctx context.Context) ([]auth.KioskToken, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, name, token_prefix, token_hash, default_dashboard_id, revoked_at_utc, last_used_at_utc, created_at_utc FROM kiosk_tokens ORDER BY created_at_utc ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]auth.KioskToken, 0)
	for rows.Next() {
		var t auth.KioskToken
		if err := rows.Scan(&t.ID, &t.Name, &t.TokenPrefix, &t.TokenHash, &t.DefaultDashboardID, &t.RevokedAtUTC, &t.LastUsedAt, &t.CreatedAtUTC); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) GetActiveKioskTokenByHash(ctx context.Context, tokenHash string) (auth.KioskToken, error) {
	var t auth.KioskToken
	err := p.pool.QueryRow(ctx,
		`SELECT id, name, token_prefix, token_hash, default_dashboard_id, revoked_at_utc, last_used_at_utc, created_at_utc
		 FROM kiosk_tokens WHERE token_hash = $1 AND revoked_at_utc IS NULL`,
		tokenHash,
	).Scan(&t.ID, &t.Name, &t.TokenPrefix, &t.TokenHash, &t.DefaultDashboardID, &t.RevokedAtUTC, &t.LastUsedAt, &t.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.KioskToken{}, ErrNotFound
	}
	return t, err
}

func (p *PostgresRepository) RevokeKioskToken(ctx context.Context, id uuid.UUID, revokedAt time.Time) error {
	tag, err := p.pool.Exec(ctx, `UPDATE kiosk_tokens SET revoked_at_utc = $2 WHERE id = $1`, id, revokedAt.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) TouchKioskToken(ctx context.Context, id uuid.UUID, usedAt time.Time) error {
	_, err := p.pool.Exec(ctx, `UPDATE kiosk_tokens SET last_used_at_utc = $2 WHERE id = $1`, id, usedAt.UTC())
	return err
}

func (p *PostgresRepository) CreateSpace(ctx context.Context, space domain.Space) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO spaces (id, name, zone_type, group_name, outdoor_reference_space_id, created_at_utc, updated_at_utc)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		space.ID, space.Name, string(space.ZoneType), space.GroupName, space.OutdoorReferenceSpaceID,
		space.CreatedAtUTC.UTC(), space.UpdatedAtUTC.UTC(),
	)
	return err
}

func (p *PostgresRepository) ListSpaces(ctx context.Context) ([]domain.Space, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, name, zone_type, group_name, outdoor_reference_space_id, created_at_utc, updated_at_utc
		 FROM spaces ORDER BY name ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Space
	for rows.Next() {
		var s domain.Space
		var z string
		if err := rows.Scan(&s.ID, &s.Name, &z, &s.GroupName, &s.OutdoorReferenceSpaceID, &s.CreatedAtUTC, &s.UpdatedAtUTC); err != nil {
			return nil, err
		}
		s.ZoneType = domain.ZoneType(z)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) GetSpace(ctx context.Context, id uuid.UUID) (domain.Space, error) {
	var s domain.Space
	var z string
	err := p.pool.QueryRow(ctx,
		`SELECT id, name, zone_type, group_name, outdoor_reference_space_id, created_at_utc, updated_at_utc
		 FROM spaces WHERE id = $1`, id,
	).Scan(&s.ID, &s.Name, &z, &s.GroupName, &s.OutdoorReferenceSpaceID, &s.CreatedAtUTC, &s.UpdatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Space{}, ErrNotFound
	}
	s.ZoneType = domain.ZoneType(z)
	return s, err
}

func (p *PostgresRepository) UpdateSpace(ctx context.Context, space domain.Space) error {
	tag, err := p.pool.Exec(ctx,
		`UPDATE spaces SET name=$2, zone_type=$3, group_name=$4, outdoor_reference_space_id=$5, updated_at_utc=$6 WHERE id=$1`,
		space.ID, space.Name, string(space.ZoneType), space.GroupName, space.OutdoorReferenceSpaceID, space.UpdatedAtUTC.UTC(),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) DeleteSpace(ctx context.Context, id uuid.UUID) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM spaces WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) UpsertSensor(ctx context.Context, sensor domain.Sensor) (domain.Sensor, error) {
	if sensor.ID == uuid.Nil {
		sensor.ID = uuid.New()
	}
	var out domain.Sensor
	err := p.pool.QueryRow(ctx,
		`INSERT INTO sensors (id, space_id, source_system, external_device_id, display_name, battery_percent, availability, last_seen_at_utc, created_at_utc)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (source_system, external_device_id) DO UPDATE SET
		   space_id = COALESCE(EXCLUDED.space_id, sensors.space_id),
		   display_name = CASE WHEN sensors.display_name <> '' THEN sensors.display_name ELSE EXCLUDED.display_name END,
		   battery_percent = CASE
		     WHEN EXCLUDED.last_seen_at_utc IS NOT NULL AND (sensors.last_seen_at_utc IS NULL OR EXCLUDED.last_seen_at_utc >= sensors.last_seen_at_utc)
		     THEN COALESCE(EXCLUDED.battery_percent, sensors.battery_percent)
		     ELSE sensors.battery_percent
		   END,
		   availability = CASE
		     WHEN EXCLUDED.last_seen_at_utc IS NOT NULL AND (sensors.last_seen_at_utc IS NULL OR EXCLUDED.last_seen_at_utc >= sensors.last_seen_at_utc) AND EXCLUDED.availability <> ''
		     THEN EXCLUDED.availability
		     ELSE sensors.availability
		   END,
		   last_seen_at_utc = CASE
		     WHEN EXCLUDED.last_seen_at_utc IS NOT NULL AND (sensors.last_seen_at_utc IS NULL OR EXCLUDED.last_seen_at_utc >= sensors.last_seen_at_utc)
		     THEN EXCLUDED.last_seen_at_utc
		     ELSE sensors.last_seen_at_utc
		   END
		 RETURNING id, space_id, source_system, external_device_id, display_name, battery_percent, availability, last_seen_at_utc, sentinel_forward_enabled, sentinel_external_device_id, created_at_utc`,
		sensor.ID, sensor.SpaceID, sensor.SourceSystem, sensor.ExternalDeviceID, sensor.DisplayName,
		sensor.BatteryPercent, sensor.Availability, sensor.LastSeenAtUTC, sensor.CreatedAtUTC.UTC(),
	).Scan(&out.ID, &out.SpaceID, &out.SourceSystem, &out.ExternalDeviceID, &out.DisplayName,
		&out.BatteryPercent, &out.Availability, &out.LastSeenAtUTC, &out.SentinelForwardEnabled, &out.SentinelExternalDeviceID, &out.CreatedAtUTC)
	return out, err
}

func (p *PostgresRepository) ListSensors(ctx context.Context) ([]domain.Sensor, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, space_id, source_system, external_device_id, display_name, battery_percent, availability, last_seen_at_utc, sentinel_forward_enabled, sentinel_external_device_id, created_at_utc
		 FROM sensors ORDER BY display_name ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Sensor, 0)
	for rows.Next() {
		var s domain.Sensor
		if err := rows.Scan(&s.ID, &s.SpaceID, &s.SourceSystem, &s.ExternalDeviceID, &s.DisplayName,
			&s.BatteryPercent, &s.Availability, &s.LastSeenAtUTC, &s.SentinelForwardEnabled, &s.SentinelExternalDeviceID, &s.CreatedAtUTC); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) ListSensorsBySpace(ctx context.Context, spaceID uuid.UUID) ([]domain.Sensor, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, space_id, source_system, external_device_id, display_name, battery_percent, availability, last_seen_at_utc, sentinel_forward_enabled, sentinel_external_device_id, created_at_utc
		 FROM sensors WHERE space_id = $1 ORDER BY display_name ASC`, spaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Sensor, 0)
	for rows.Next() {
		var s domain.Sensor
		if err := rows.Scan(&s.ID, &s.SpaceID, &s.SourceSystem, &s.ExternalDeviceID, &s.DisplayName,
			&s.BatteryPercent, &s.Availability, &s.LastSeenAtUTC, &s.SentinelForwardEnabled, &s.SentinelExternalDeviceID, &s.CreatedAtUTC); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) UpdateSensorAssignment(ctx context.Context, sensorID uuid.UUID, spaceID *uuid.UUID, displayName string) (domain.Sensor, error) {
	var out domain.Sensor
	err := p.pool.QueryRow(ctx,
		`UPDATE sensors
		 SET space_id = $2,
		     display_name = CASE WHEN $3 <> '' THEN $3 ELSE display_name END
		 WHERE id = $1
		 RETURNING id, space_id, source_system, external_device_id, display_name, battery_percent, availability, last_seen_at_utc, sentinel_forward_enabled, sentinel_external_device_id, created_at_utc`,
		sensorID, spaceID, displayName,
	).Scan(&out.ID, &out.SpaceID, &out.SourceSystem, &out.ExternalDeviceID, &out.DisplayName,
		&out.BatteryPercent, &out.Availability, &out.LastSeenAtUTC, &out.SentinelForwardEnabled, &out.SentinelExternalDeviceID, &out.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Sensor{}, ErrNotFound
	}
	return out, err
}

func (p *PostgresRepository) UpdateSensorForwarding(ctx context.Context, sensorID uuid.UUID, enabled bool, externalDeviceID *string) (domain.Sensor, error) {
	var out domain.Sensor
	err := p.pool.QueryRow(ctx,
		`UPDATE sensors
		 SET sentinel_forward_enabled = $2,
		     sentinel_external_device_id = $3
		 WHERE id = $1
		 RETURNING id, space_id, source_system, external_device_id, display_name, battery_percent, availability, last_seen_at_utc, sentinel_forward_enabled, sentinel_external_device_id, created_at_utc`,
		sensorID, enabled, externalDeviceID,
	).Scan(&out.ID, &out.SpaceID, &out.SourceSystem, &out.ExternalDeviceID, &out.DisplayName,
		&out.BatteryPercent, &out.Availability, &out.LastSeenAtUTC, &out.SentinelForwardEnabled, &out.SentinelExternalDeviceID, &out.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Sensor{}, ErrNotFound
	}
	return out, err
}

func (p *PostgresRepository) CreateCalibration(ctx context.Context, cal domain.SensorCalibration) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO sensor_calibrations (id, sensor_id, metric_type, offset_value, reason, valid_from_utc, created_by_user_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		cal.ID, cal.SensorID, string(cal.MetricType), cal.OffsetValue, cal.Reason, cal.ValidFromUTC.UTC(), cal.CreatedByUserID,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrNotFound
	}
	return err
}

func (p *PostgresRepository) ListCalibrations(ctx context.Context, sensorID uuid.UUID) ([]domain.SensorCalibration, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, sensor_id, metric_type, offset_value, reason, valid_from_utc, created_by_user_id
		 FROM sensor_calibrations WHERE sensor_id = $1 ORDER BY valid_from_utc DESC`,
		sensorID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SensorCalibration, 0)
	for rows.Next() {
		var c domain.SensorCalibration
		var m string
		if err := rows.Scan(&c.ID, &c.SensorID, &m, &c.OffsetValue, &c.Reason, &c.ValidFromUTC, &c.CreatedByUserID); err != nil {
			return nil, err
		}
		c.MetricType = domain.MetricType(m)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) ListDashboards(ctx context.Context) ([]domain.Dashboard, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, name, is_default, widgets_json, created_at_utc, updated_at_utc FROM dashboards ORDER BY name ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Dashboard, 0)
	for rows.Next() {
		var d domain.Dashboard
		var raw []byte
		if err := rows.Scan(&d.ID, &d.Name, &d.IsDefault, &raw, &d.CreatedAtUTC, &d.UpdatedAtUTC); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &d.Widgets); err != nil || d.Widgets == nil {
			d.Widgets = []domain.DashboardWidget{}
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) UpsertDashboard(ctx context.Context, d domain.Dashboard) error {
	raw, err := json.Marshal(d.Widgets)
	if err != nil {
		return err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	if d.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE dashboards SET is_default = FALSE WHERE id <> $1 AND is_default = TRUE`, d.ID); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO dashboards (id, name, is_default, widgets_json, created_at_utc, updated_at_utc)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (id) DO UPDATE SET
		   name = EXCLUDED.name,
		   is_default = EXCLUDED.is_default,
		   widgets_json = EXCLUDED.widgets_json,
		   updated_at_utc = EXCLUDED.updated_at_utc`,
		d.ID, d.Name, d.IsDefault, raw, d.CreatedAtUTC.UTC(), d.UpdatedAtUTC.UTC(),
	); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func (p *PostgresRepository) DeleteDashboard(ctx context.Context, id uuid.UUID) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM dashboards WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) GetActiveCalibration(ctx context.Context, sensorID uuid.UUID, metric domain.MetricType, atUTC time.Time) (*domain.SensorCalibration, error) {
	var c domain.SensorCalibration
	var m string
	err := p.pool.QueryRow(ctx,
		`SELECT id, sensor_id, metric_type, offset_value, reason, valid_from_utc, created_by_user_id
		 FROM sensor_calibrations
		 WHERE sensor_id = $1 AND metric_type = $2 AND valid_from_utc <= $3
		 ORDER BY valid_from_utc DESC LIMIT 1`,
		sensorID, string(metric), atUTC.UTC(),
	).Scan(&c.ID, &c.SensorID, &m, &c.OffsetValue, &c.Reason, &c.ValidFromUTC, &c.CreatedByUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.MetricType = domain.MetricType(m)
	return &c, nil
}

func (p *PostgresRepository) InsertObservationIdempotent(ctx context.Context, obs domain.Observation) (bool, error) {
	tag, err := p.pool.Exec(ctx,
		`INSERT INTO observations (
			id, sensor_id, space_id, collector_id, external_reading_id, metric_type,
			raw_value, corrected_value, unit, calibration_id, quality_status, evidence_type,
			observed_at_utc, ingested_at_utc
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT DO NOTHING`,
		obs.ID, obs.SensorID, obs.SpaceID, obs.CollectorID, obs.ExternalReadingID, string(obs.MetricType),
		obs.RawValue, obs.CorrectedValue, obs.Unit, obs.CalibrationID, string(obs.QualityStatus), string(obs.EvidenceType),
		obs.ObservedAtUTC.UTC(), obs.IngestedAtUTC.UTC(),
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (p *PostgresRepository) GetLatestObservationsBySpace(ctx context.Context, spaceID uuid.UUID) ([]domain.Observation, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT DISTINCT ON (metric_type)
			id, sensor_id, space_id, collector_id, external_reading_id, metric_type,
			raw_value, corrected_value, unit, calibration_id, quality_status, evidence_type,
			observed_at_utc, ingested_at_utc
		 FROM observations
		 WHERE space_id = $1
		 ORDER BY metric_type, observed_at_utc DESC`,
		spaceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Observation
	for rows.Next() {
		var o domain.Observation
		var m, q, e string
		if err := rows.Scan(&o.ID, &o.SensorID, &o.SpaceID, &o.CollectorID, &o.ExternalReadingID, &m,
			&o.RawValue, &o.CorrectedValue, &o.Unit, &o.CalibrationID, &q, &e,
			&o.ObservedAtUTC, &o.IngestedAtUTC); err != nil {
			return nil, err
		}
		o.MetricType = domain.MetricType(m)
		o.QualityStatus = domain.QualityStatus(q)
		o.EvidenceType = domain.EvidenceType(e)
		out = append(out, o)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) GetAllLatestObservations(ctx context.Context) (map[uuid.UUID][]domain.Observation, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT DISTINCT ON (space_id, metric_type)
			id, sensor_id, space_id, collector_id, external_reading_id, metric_type,
			raw_value, corrected_value, unit, calibration_id, quality_status, evidence_type,
			observed_at_utc, ingested_at_utc
		 FROM observations
		 WHERE space_id IS NOT NULL
		 ORDER BY space_id, metric_type, observed_at_utc DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uuid.UUID][]domain.Observation)
	for rows.Next() {
		var o domain.Observation
		var m, q, e string
		if err := rows.Scan(&o.ID, &o.SensorID, &o.SpaceID, &o.CollectorID, &o.ExternalReadingID, &m,
			&o.RawValue, &o.CorrectedValue, &o.Unit, &o.CalibrationID, &q, &e,
			&o.ObservedAtUTC, &o.IngestedAtUTC); err != nil {
			return nil, err
		}
		o.MetricType = domain.MetricType(m)
		o.QualityStatus = domain.QualityStatus(q)
		o.EvidenceType = domain.EvidenceType(e)
		if o.SpaceID != nil {
			result[*o.SpaceID] = append(result[*o.SpaceID], o)
		}
	}
	return result, rows.Err()
}

func defaultUnitForMetric(metric domain.MetricType) string {
	switch metric {
	case domain.MetricTemperature:
		return "°C"
	case domain.MetricRelativeHumidity:
		return "%"
	case domain.MetricCO2:
		return "ppm"
	default:
		return ""
	}
}

func (p *PostgresRepository) GetHistory(ctx context.Context, spaceID uuid.UUID, metric domain.MetricType, fromUTC, toUTC time.Time) ([]domain.Observation, error) {
	from := fromUTC.UTC()
	to := toUTC.UTC()

	rows, err := p.pool.Query(ctx,
		`SELECT id, sensor_id, space_id, collector_id, external_reading_id, metric_type,
			raw_value, corrected_value, unit, calibration_id, quality_status, evidence_type,
			observed_at_utc, ingested_at_utc
		 FROM observations
		 WHERE space_id = $1 AND metric_type = $2 AND observed_at_utc >= $3 AND observed_at_utc <= $4
		 ORDER BY observed_at_utc ASC`,
		spaceID, string(metric), from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rawObs []domain.Observation
	for rows.Next() {
		var o domain.Observation
		var m, q, e string
		if err := rows.Scan(&o.ID, &o.SensorID, &o.SpaceID, &o.CollectorID, &o.ExternalReadingID, &m,
			&o.RawValue, &o.CorrectedValue, &o.Unit, &o.CalibrationID, &q, &e,
			&o.ObservedAtUTC, &o.IngestedAtUTC); err != nil {
			return nil, err
		}
		o.MetricType = domain.MetricType(m)
		o.QualityStatus = domain.QualityStatus(q)
		o.EvidenceType = domain.EvidenceType(e)
		rawObs = append(rawObs, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Fallback to hourly rollups for older ranges where raw observations were pruned by retention (FR-035, NFR-008).
	rollupEnd := to
	if len(rawObs) > 0 {
		rollupEnd = rawObs[0].ObservedAtUTC.UTC().Truncate(time.Hour)
	}
	if !rollupEnd.After(from) {
		return rawObs, nil
	}

	rRows, err := p.pool.Query(ctx,
		`SELECT bucket_start_utc, time_weighted_avg
		 FROM observation_rollups_hourly
		 WHERE space_id = $1 AND metric_type = $2 AND bucket_start_utc >= $3 AND bucket_start_utc < $4
		 ORDER BY bucket_start_utc ASC`,
		spaceID, string(metric), from, rollupEnd,
	)
	if err != nil {
		return nil, err
	}
	defer rRows.Close()

	unit := defaultUnitForMetric(metric)
	if len(rawObs) > 0 && rawObs[0].Unit != "" {
		unit = rawObs[0].Unit
	}
	var rollups []domain.Observation
	for rRows.Next() {
		var bucketStart time.Time
		var avgVal float64
		if err := rRows.Scan(&bucketStart, &avgVal); err != nil {
			return nil, err
		}
		spID := spaceID
		rollups = append(rollups, domain.Observation{
			SpaceID:        &spID,
			MetricType:     metric,
			RawValue:       avgVal,
			CorrectedValue: avgVal,
			Unit:           unit,
			QualityStatus:  domain.QualityOK,
			EvidenceType:   domain.EvidenceDerived,
			ObservedAtUTC:  bucketStart.UTC(),
			IngestedAtUTC:  bucketStart.UTC(),
		})
	}
	if err := rRows.Err(); err != nil {
		return nil, err
	}
	if len(rollups) == 0 {
		return rawObs, nil
	}
	return append(rollups, rawObs...), nil
}
