package storage

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (p *PostgresRepository) ListComfortProfiles(ctx context.Context, spaceID *uuid.UUID) ([]domain.ComfortProfile, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if spaceID != nil {
		rows, err = p.pool.Query(ctx,
			`SELECT id, space_id, name, season, days_of_week, start_time_local, end_time_local, priority,
				temp_min_c, temp_max_c, humidity_min_pct, humidity_max_pct, co2_max_ppm,
				hysteresis_temp_c, hysteresis_abs_humidity_gm3, quiet_start_local, quiet_end_local,
				enabled, created_at_utc, updated_at_utc
			 FROM comfort_profiles WHERE space_id = $1 ORDER BY priority DESC, name ASC`, *spaceID,
		)
	} else {
		rows, err = p.pool.Query(ctx,
			`SELECT id, space_id, name, season, days_of_week, start_time_local, end_time_local, priority,
				temp_min_c, temp_max_c, humidity_min_pct, humidity_max_pct, co2_max_ppm,
				hysteresis_temp_c, hysteresis_abs_humidity_gm3, quiet_start_local, quiet_end_local,
				enabled, created_at_utc, updated_at_utc
			 FROM comfort_profiles ORDER BY priority DESC, name ASC`,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ComfortProfile, 0)
	for rows.Next() {
		var cp domain.ComfortProfile
		var season string
		if err := rows.Scan(&cp.ID, &cp.SpaceID, &cp.Name, &season, &cp.DaysOfWeek, &cp.StartTimeLocal, &cp.EndTimeLocal, &cp.Priority,
			&cp.TempMinC, &cp.TempMaxC, &cp.HumidityMinPct, &cp.HumidityMaxPct, &cp.CO2MaxPPM,
			&cp.HysteresisTempC, &cp.HysteresisAbsHumidityGm3, &cp.QuietStartLocal, &cp.QuietEndLocal,
			&cp.Enabled, &cp.CreatedAtUTC, &cp.UpdatedAtUTC); err != nil {
			return nil, err
		}
		cp.Season = domain.Season(season)
		out = append(out, cp)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) UpsertComfortProfile(ctx context.Context, cp domain.ComfortProfile) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO comfort_profiles (
			id, space_id, name, season, days_of_week, start_time_local, end_time_local, priority,
			temp_min_c, temp_max_c, humidity_min_pct, humidity_max_pct, co2_max_ppm,
			hysteresis_temp_c, hysteresis_abs_humidity_gm3, quiet_start_local, quiet_end_local,
			enabled, created_at_utc, updated_at_utc
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		ON CONFLICT (id) DO UPDATE SET
			space_id=EXCLUDED.space_id, name=EXCLUDED.name, season=EXCLUDED.season, days_of_week=EXCLUDED.days_of_week,
			start_time_local=EXCLUDED.start_time_local, end_time_local=EXCLUDED.end_time_local,
			priority=EXCLUDED.priority, temp_min_c=EXCLUDED.temp_min_c, temp_max_c=EXCLUDED.temp_max_c,
			humidity_min_pct=EXCLUDED.humidity_min_pct, humidity_max_pct=EXCLUDED.humidity_max_pct,
			co2_max_ppm=EXCLUDED.co2_max_ppm, hysteresis_temp_c=EXCLUDED.hysteresis_temp_c,
			hysteresis_abs_humidity_gm3=EXCLUDED.hysteresis_abs_humidity_gm3,
			quiet_start_local=EXCLUDED.quiet_start_local, quiet_end_local=EXCLUDED.quiet_end_local,
			enabled=EXCLUDED.enabled, updated_at_utc=EXCLUDED.updated_at_utc`,
		cp.ID, cp.SpaceID, cp.Name, string(cp.Season), cp.DaysOfWeek, cp.StartTimeLocal, cp.EndTimeLocal, cp.Priority,
		cp.TempMinC, cp.TempMaxC, cp.HumidityMinPct, cp.HumidityMaxPct, cp.CO2MaxPPM,
		cp.HysteresisTempC, cp.HysteresisAbsHumidityGm3, cp.QuietStartLocal, cp.QuietEndLocal,
		cp.Enabled, cp.CreatedAtUTC.UTC(), cp.UpdatedAtUTC.UTC(),
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrNotFound
	}
	return err
}

func (p *PostgresRepository) DeleteComfortProfile(ctx context.Context, id uuid.UUID) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM comfort_profiles WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) StartVentilationSession(ctx context.Context, s domain.VentilationSession) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	var activeCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM ventilation_sessions WHERE space_id = $1 AND ended_at_utc IS NULL`, s.SpaceID).Scan(&activeCount); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if activeCount > 0 {
		_ = tx.Rollback(ctx)
		return ErrConflict
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO ventilation_sessions (
			id, space_id, goal, source, started_at_utc, ended_at_utc,
			start_temp_c, end_temp_c, start_humidity_pct, end_humidity_pct,
			start_outdoor_temp_c, target_temp_c, goal_achieved, outcome_summary, evidence_type, created_at_utc
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		s.ID, s.SpaceID, s.Goal, s.Source, s.StartedAtUTC.UTC(), s.EndedAtUTC,
		s.StartTempC, s.EndTempC, s.StartHumidityPct, s.EndHumidityPct,
		s.StartOutdoorTempC, s.TargetTempC, s.GoalAchieved, s.OutcomeSummary, string(s.EvidenceType), s.CreatedAtUTC.UTC(),
	)
	if err != nil {
		_ = tx.Rollback(ctx)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23503" {
				return ErrNotFound
			}
			if pgErr.Code == "23505" {
				return ErrConflict
			}
		}
		return err
	}
	return tx.Commit(ctx)
}

func (p *PostgresRepository) GetActiveVentilationSession(ctx context.Context, spaceID uuid.UUID) (*domain.VentilationSession, error) {
	var s domain.VentilationSession
	var ev string
	err := p.pool.QueryRow(ctx,
		`SELECT id, space_id, goal, source, started_at_utc, ended_at_utc,
			start_temp_c, end_temp_c, start_humidity_pct, end_humidity_pct,
			start_outdoor_temp_c, target_temp_c, goal_achieved, outcome_summary, evidence_type, created_at_utc
		 FROM ventilation_sessions WHERE space_id = $1 AND ended_at_utc IS NULL
		 ORDER BY started_at_utc DESC LIMIT 1`, spaceID,
	).Scan(&s.ID, &s.SpaceID, &s.Goal, &s.Source, &s.StartedAtUTC, &s.EndedAtUTC,
		&s.StartTempC, &s.EndTempC, &s.StartHumidityPct, &s.EndHumidityPct,
		&s.StartOutdoorTempC, &s.TargetTempC, &s.GoalAchieved, &s.OutcomeSummary, &ev, &s.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.EvidenceType = domain.EvidenceType(ev)
	return &s, nil
}

func (p *PostgresRepository) GetVentilationSession(ctx context.Context, id uuid.UUID) (domain.VentilationSession, error) {
	var s domain.VentilationSession
	var ev string
	err := p.pool.QueryRow(ctx,
		`SELECT id, space_id, goal, source, started_at_utc, ended_at_utc,
			start_temp_c, end_temp_c, start_humidity_pct, end_humidity_pct,
			start_outdoor_temp_c, target_temp_c, goal_achieved, outcome_summary, evidence_type, created_at_utc
		 FROM ventilation_sessions WHERE id = $1`, id,
	).Scan(&s.ID, &s.SpaceID, &s.Goal, &s.Source, &s.StartedAtUTC, &s.EndedAtUTC,
		&s.StartTempC, &s.EndTempC, &s.StartHumidityPct, &s.EndHumidityPct,
		&s.StartOutdoorTempC, &s.TargetTempC, &s.GoalAchieved, &s.OutcomeSummary, &ev, &s.CreatedAtUTC)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.VentilationSession{}, ErrNotFound
	}
	s.EvidenceType = domain.EvidenceType(ev)
	return s, err
}

func (p *PostgresRepository) UpdateVentilationSession(ctx context.Context, s domain.VentilationSession) error {
	tag, err := p.pool.Exec(ctx,
		`UPDATE ventilation_sessions SET
			ended_at_utc=$2, end_temp_c=$3, end_humidity_pct=$4,
			goal_achieved=$5, outcome_summary=$6
		 WHERE id = $1 AND ended_at_utc IS NULL`,
		s.ID, s.EndedAtUTC, s.EndTempC, s.EndHumidityPct, s.GoalAchieved, s.OutcomeSummary,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

func (p *PostgresRepository) ListVentilationSessions(ctx context.Context, spaceID *uuid.UUID, limit int) ([]domain.VentilationSession, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var (
		rows pgx.Rows
		err  error
	)
	if spaceID != nil {
		rows, err = p.pool.Query(ctx,
			`SELECT id, space_id, goal, source, started_at_utc, ended_at_utc,
				start_temp_c, end_temp_c, start_humidity_pct, end_humidity_pct,
				start_outdoor_temp_c, target_temp_c, goal_achieved, outcome_summary, evidence_type, created_at_utc
			 FROM ventilation_sessions WHERE space_id = $1 ORDER BY started_at_utc DESC LIMIT $2`, *spaceID, limit,
		)
	} else {
		rows, err = p.pool.Query(ctx,
			`SELECT id, space_id, goal, source, started_at_utc, ended_at_utc,
				start_temp_c, end_temp_c, start_humidity_pct, end_humidity_pct,
				start_outdoor_temp_c, target_temp_c, goal_achieved, outcome_summary, evidence_type, created_at_utc
			 FROM ventilation_sessions ORDER BY started_at_utc DESC LIMIT $1`, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.VentilationSession, 0)
	for rows.Next() {
		var s domain.VentilationSession
		var ev string
		if err := rows.Scan(&s.ID, &s.SpaceID, &s.Goal, &s.Source, &s.StartedAtUTC, &s.EndedAtUTC,
			&s.StartTempC, &s.EndTempC, &s.StartHumidityPct, &s.EndHumidityPct,
			&s.StartOutdoorTempC, &s.TargetTempC, &s.GoalAchieved, &s.OutcomeSummary, &ev, &s.CreatedAtUTC); err != nil {
			return nil, err
		}
		s.EvidenceType = domain.EvidenceType(ev)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) CreateNotificationIfNotRecent(ctx context.Context, n domain.Notification, cooldown time.Duration) (bool, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('hestia_notif_' || $1))`, n.DedupKey); err != nil {
		_ = tx.Rollback(ctx)
		return false, err
	}
	cutoff := n.CreatedAtUTC.UTC().Add(-cooldown)
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM notifications WHERE dedup_key = $1 AND created_at_utc > $2)`,
		n.DedupKey, cutoff,
	).Scan(&exists); err != nil {
		_ = tx.Rollback(ctx)
		return false, err
	}
	if exists {
		_ = tx.Rollback(ctx)
		return false, nil
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO notifications (
			id, space_id, dedup_key, category, severity, title, body, reason, recommended_action, evidence_type, created_at_utc
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		n.ID, n.SpaceID, n.DedupKey, n.Category, n.Severity, n.Title, n.Body, n.Reason,
		n.RecommendedAction, string(n.EvidenceType), n.CreatedAtUTC.UTC(),
	); err != nil {
		_ = tx.Rollback(ctx)
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (p *PostgresRepository) ListNotifications(ctx context.Context, limit int) ([]domain.Notification, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := p.pool.Query(ctx,
		`SELECT id, space_id, dedup_key, category, severity, title, body, reason, recommended_action, evidence_type, read_at_utc, created_at_utc
		 FROM notifications ORDER BY created_at_utc DESC LIMIT $1`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Notification, 0)
	for rows.Next() {
		var n domain.Notification
		var ev string
		if err := rows.Scan(&n.ID, &n.SpaceID, &n.DedupKey, &n.Category, &n.Severity, &n.Title, &n.Body,
			&n.Reason, &n.RecommendedAction, &ev, &n.ReadAtUTC, &n.CreatedAtUTC); err != nil {
			return nil, err
		}
		n.EvidenceType = domain.EvidenceType(ev)
		out = append(out, n)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) MarkNotificationRead(ctx context.Context, id uuid.UUID, readAt time.Time) error {
	tag, err := p.pool.Exec(ctx, `UPDATE notifications SET read_at_utc = $2 WHERE id = $1`, id, readAt.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) SavePushSubscription(ctx context.Context, sub domain.PushSubscription) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh_key, auth_key, user_agent, created_at_utc)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)
		 ON CONFLICT (user_id, endpoint) DO UPDATE SET
		   p256dh_key = EXCLUDED.p256dh_key,
		   auth_key = EXCLUDED.auth_key, user_agent = EXCLUDED.user_agent`,
		sub.ID, sub.UserID, sub.Endpoint, sub.P256DHKey, sub.AuthKey, sub.UserAgent, sub.CreatedAtUTC.UTC(),
	)
	return err
}

func (p *PostgresRepository) ListPushSubscriptions(ctx context.Context) ([]domain.PushSubscription, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, user_id, endpoint, p256dh_key, auth_key, user_agent, created_at_utc
		 FROM push_subscriptions ORDER BY created_at_utc DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PushSubscription, 0)
	for rows.Next() {
		var sub domain.PushSubscription
		if err := rows.Scan(&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256DHKey, &sub.AuthKey, &sub.UserAgent, &sub.CreatedAtUTC); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) DeletePushSubscription(ctx context.Context, userID uuid.UUID, endpoint string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1 AND endpoint = $2`, userID, endpoint)
	return err
}
