package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/jackc/pgx/v5"
)

func (p *PostgresRepository) SaveMonthlyReport(ctx context.Context, r domain.MonthlyReport) error {
	raw, err := json.Marshal(r.Payload)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx,
		`INSERT INTO monthly_reports (id, year, month, timezone, payload_json, created_at_utc)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (year, month) DO UPDATE SET
		   timezone = EXCLUDED.timezone,
		   payload_json = EXCLUDED.payload_json,
		   created_at_utc = EXCLUDED.created_at_utc`,
		r.ID, r.Year, r.Month, r.Timezone, raw, r.CreatedAtUTC.UTC(),
	)
	return err
}

func (p *PostgresRepository) GetMonthlyReport(ctx context.Context, year, month int) (domain.MonthlyReport, error) {
	var r domain.MonthlyReport
	var raw []byte
	err := p.pool.QueryRow(ctx,
		`SELECT id, year, month, timezone, payload_json, created_at_utc
		 FROM monthly_reports WHERE year = $1 AND month = $2`,
		year, month,
	).Scan(&r.ID, &r.Year, &r.Month, &r.Timezone, &raw, &r.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.MonthlyReport{}, ErrNotFound
	}
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	if err := json.Unmarshal(raw, &r.Payload); err != nil {
		return domain.MonthlyReport{}, err
	}
	return r, nil
}

func (p *PostgresRepository) ListMonthlyReports(ctx context.Context, limit int) ([]domain.MonthlyReport, error) {
	if limit <= 0 || limit > 120 {
		limit = 24
	}
	rows, err := p.pool.Query(ctx,
		`SELECT id, year, month, timezone, payload_json, created_at_utc
		 FROM monthly_reports ORDER BY year DESC, month DESC LIMIT $1`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.MonthlyReport, 0)
	for rows.Next() {
		var r domain.MonthlyReport
		var raw []byte
		if err := rows.Scan(&r.ID, &r.Year, &r.Month, &r.Timezone, &raw, &r.CreatedAtUTC); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &r.Payload); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) GetRetentionSettings(ctx context.Context) (domain.RetentionSettings, error) {
	var s domain.RetentionSettings
	err := p.pool.QueryRow(ctx,
		`SELECT raw_retention_days, rollup_retention_days, updated_at_utc FROM retention_settings WHERE id = 1`,
	).Scan(&s.RawRetentionDays, &s.RollupRetentionDays, &s.UpdatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.RetentionSettings{RawRetentionDays: 730, RollupRetentionDays: 3650, UpdatedAtUTC: time.Now().UTC()}, nil
	}
	return s, err
}

func (p *PostgresRepository) UpdateRetentionSettings(ctx context.Context, s domain.RetentionSettings) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO retention_settings (id, raw_retention_days, rollup_retention_days, updated_at_utc)
		 VALUES (1, $1, $2, $3)
		 ON CONFLICT (id) DO UPDATE SET
		   raw_retention_days = EXCLUDED.raw_retention_days,
		   rollup_retention_days = EXCLUDED.rollup_retention_days,
		   updated_at_utc = EXCLUDED.updated_at_utc`,
		s.RawRetentionDays, s.RollupRetentionDays, s.UpdatedAtUTC.UTC(),
	)
	return err
}

// RunHourlyRollupAndRetention transactionally populates hourly rollups for all completed
// hours (including any observations about to be pruned) before enforcing raw/rollup retention (FR-035, NFR-008).
func (p *PostgresRepository) RunHourlyRollupAndRetention(ctx context.Context, nowUTC time.Time) error {
	settings, err := p.GetRetentionSettings(ctx)
	if err != nil {
		return err
	}
	cutoffHour := nowUTC.UTC().Truncate(time.Hour)
	rawCutoff := nowUTC.UTC().AddDate(0, 0, -settings.RawRetentionDays)
	rollupCutoff := nowUTC.UTC().AddDate(0, 0, -settings.RollupRetentionDays)

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}

	// Roll up any completed hours still present in observations (guarantees zero data loss before pruning).
	if _, err := tx.Exec(ctx,
		`INSERT INTO observation_rollups_hourly (
			space_id, metric_type, bucket_start_utc, min_value, max_value, time_weighted_avg, sample_count, data_incomplete
		)
		SELECT
			space_id,
			metric_type,
			date_trunc('hour', observed_at_utc AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AS bucket_start_utc,
			MIN(corrected_value),
			MAX(corrected_value),
			AVG(corrected_value),
			COUNT(*)::INTEGER,
			COUNT(*) < 2
		FROM observations
		WHERE space_id IS NOT NULL
		  AND quality_status = 'ok'
		  AND observed_at_utc < $1
		GROUP BY space_id, metric_type, bucket_start_utc
		ON CONFLICT (space_id, metric_type, bucket_start_utc) DO UPDATE SET
			min_value = EXCLUDED.min_value,
			max_value = EXCLUDED.max_value,
			time_weighted_avg = EXCLUDED.time_weighted_avg,
			sample_count = EXCLUDED.sample_count,
			data_incomplete = EXCLUDED.data_incomplete`,
		cutoffHour,
	); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM observations WHERE observed_at_utc < $1`, rawCutoff); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM observation_rollups_hourly WHERE bucket_start_utc < $1`, rollupCutoff); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}
