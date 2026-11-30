-- Hestia's Harmony — Initial PostgreSQL 18 Schema (Milestone 1)
-- All timestamps are UTC (TIMESTAMPTZ).

CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at_utc TIMESTAMPTZ NOT NULL,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at_utc);

CREATE TABLE IF NOT EXISTS collector_tokens (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    token_prefix TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    revoked_at_utc TIMESTAMPTZ,
    last_used_at_utc TIMESTAMPTZ,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS kiosk_tokens (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    token_prefix TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    default_dashboard_id TEXT,
    revoked_at_utc TIMESTAMPTZ,
    last_used_at_utc TIMESTAMPTZ,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS spaces (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    zone_type TEXT NOT NULL CHECK (zone_type IN ('indoor', 'sheltered_outdoor', 'outdoor')),
    group_name TEXT,
    outdoor_reference_space_id UUID REFERENCES spaces(id) ON DELETE SET NULL,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_spaces_zone_type ON spaces(zone_type);

CREATE TABLE IF NOT EXISTS sensors (
    id UUID PRIMARY KEY,
    space_id UUID REFERENCES spaces(id) ON DELETE SET NULL,
    source_system TEXT NOT NULL,
    external_device_id TEXT NOT NULL,
    display_name TEXT NOT NULL,
    battery_percent DOUBLE PRECISION,
    availability TEXT NOT NULL DEFAULT 'unknown' CHECK (availability IN ('online', 'offline', 'unknown')),
    last_seen_at_utc TIMESTAMPTZ,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (source_system, external_device_id)
);
CREATE INDEX IF NOT EXISTS idx_sensors_space_id ON sensors(space_id);

CREATE TABLE IF NOT EXISTS sensor_calibrations (
    id UUID PRIMARY KEY,
    sensor_id UUID NOT NULL REFERENCES sensors(id) ON DELETE CASCADE,
    metric_type TEXT NOT NULL,
    offset_value DOUBLE PRECISION NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    valid_from_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_sensor_calibrations_lookup
    ON sensor_calibrations(sensor_id, metric_type, valid_from_utc DESC);

-- Native PostgreSQL 18 monthly range partitioning for multi-year time-series retention.
CREATE TABLE IF NOT EXISTS observations (
    id UUID NOT NULL,
    sensor_id UUID NOT NULL REFERENCES sensors(id) ON DELETE CASCADE,
    space_id UUID REFERENCES spaces(id) ON DELETE SET NULL,
    collector_id UUID REFERENCES collector_tokens(id) ON DELETE SET NULL,
    external_reading_id TEXT,
    metric_type TEXT NOT NULL,
    raw_value DOUBLE PRECISION NOT NULL,
    corrected_value DOUBLE PRECISION NOT NULL,
    unit TEXT NOT NULL,
    calibration_id UUID REFERENCES sensor_calibrations(id) ON DELETE SET NULL,
    quality_status TEXT NOT NULL DEFAULT 'ok'
        CHECK (quality_status IN ('ok', 'out_of_range', 'spike', 'stale', 'sensor_conflict')),
    evidence_type TEXT NOT NULL DEFAULT 'measured'
        CHECK (evidence_type IN ('measured', 'derived', 'estimated', 'forecast')),
    observed_at_utc TIMESTAMPTZ NOT NULL,
    ingested_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id, observed_at_utc)
) PARTITION BY RANGE (observed_at_utc);

-- Default partition catches out-of-window or late backfill rows safely.
CREATE TABLE IF NOT EXISTS observations_default PARTITION OF observations DEFAULT;

CREATE INDEX IF NOT EXISTS idx_observations_space_metric_time
    ON observations(space_id, metric_type, observed_at_utc DESC);

CREATE INDEX IF NOT EXISTS idx_observations_sensor_metric_time
    ON observations(sensor_id, metric_type, observed_at_utc DESC);

CREATE UNIQUE INDEX IF NOT EXISTS uq_observations_collector_reading
    ON observations(collector_id, external_reading_id, observed_at_utc)
    WHERE collector_id IS NOT NULL AND external_reading_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_observations_sensor_metric_time
    ON observations(sensor_id, metric_type, observed_at_utc);

-- Safely provisions a monthly partition even if rows already landed in observations_default
-- (e.g., after >1 month uptime or historical backfill). Concurrency-safe via advisory lock.
CREATE OR REPLACE FUNCTION ensure_observations_partition(target_time TIMESTAMPTZ)
RETURNS VOID AS $$
DECLARE
    month_start TIMESTAMPTZ := date_trunc('month', target_time AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';
    month_end   TIMESTAMPTZ := month_start + INTERVAL '1 month';
    part_name   TEXT := 'observations_' || to_char(month_start AT TIME ZONE 'UTC', 'YYYY_MM');
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('hestia_part_' || part_name));

    IF to_regclass(part_name) IS NOT NULL THEN
        RETURN;
    END IF;

    -- Stage any matching rows currently in observations_default so partition creation cannot fail.
    CREATE TEMP TABLE IF NOT EXISTS _hestia_part_stage (LIKE observations) ON COMMIT DROP;
    TRUNCATE _hestia_part_stage;

    WITH moved AS (
        DELETE FROM observations_default
        WHERE observed_at_utc >= month_start AND observed_at_utc < month_end
        RETURNING *
    )
    INSERT INTO _hestia_part_stage SELECT * FROM moved;

    EXECUTE format(
        'CREATE TABLE IF NOT EXISTS %I PARTITION OF observations FOR VALUES FROM (%L) TO (%L)',
        part_name, month_start, month_end
    );

    INSERT INTO observations SELECT * FROM _hestia_part_stage ON CONFLICT DO NOTHING;
END;
$$ LANGUAGE plpgsql;

-- Hourly rollup table prepared for multi-year retention & downsampling (FR-035 / NFR-008).
CREATE TABLE IF NOT EXISTS observation_rollups_hourly (
    space_id UUID NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    metric_type TEXT NOT NULL,
    bucket_start_utc TIMESTAMPTZ NOT NULL,
    min_value DOUBLE PRECISION NOT NULL,
    max_value DOUBLE PRECISION NOT NULL,
    time_weighted_avg DOUBLE PRECISION NOT NULL,
    sample_count INTEGER NOT NULL,
    data_incomplete BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (space_id, metric_type, bucket_start_utc)
);
