-- Hestia's Harmony — Milestone 3 Schema:
-- Comfort Profiles (FR-016..019), Ventilation Sessions (FR-027..030),
-- Notification History, Quiet Hours & Push Subscriptions (FR-040..043).

CREATE TABLE IF NOT EXISTS comfort_profiles (
    id UUID PRIMARY KEY,
    space_id UUID NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    season TEXT NOT NULL DEFAULT 'all' CHECK (season IN ('all', 'summer', 'winter', 'transition')),
    days_of_week TEXT NOT NULL DEFAULT 'mon,tue,wed,thu,fri,sat,sun',
    start_time_local TEXT NOT NULL DEFAULT '00:00',
    end_time_local TEXT NOT NULL DEFAULT '23:59',
    priority INTEGER NOT NULL DEFAULT 10,
    temp_min_c DOUBLE PRECISION NOT NULL,
    temp_max_c DOUBLE PRECISION NOT NULL,
    humidity_min_pct DOUBLE PRECISION,
    humidity_max_pct DOUBLE PRECISION,
    co2_max_ppm DOUBLE PRECISION,
    hysteresis_temp_c DOUBLE PRECISION NOT NULL DEFAULT 0.4,
    hysteresis_abs_humidity_gm3 DOUBLE PRECISION NOT NULL DEFAULT 0.8,
    quiet_start_local TEXT,
    quiet_end_local TEXT,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (temp_max_c > temp_min_c)
);
CREATE INDEX IF NOT EXISTS idx_comfort_profiles_space ON comfort_profiles(space_id);

CREATE TABLE IF NOT EXISTS ventilation_sessions (
    id UUID PRIMARY KEY,
    space_id UUID NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    goal TEXT NOT NULL CHECK (goal IN ('cooling', 'air_exchange', 'dehumidification', 'air_quality')),
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'estimated')),
    started_at_utc TIMESTAMPTZ NOT NULL,
    ended_at_utc TIMESTAMPTZ,
    start_temp_c DOUBLE PRECISION,
    end_temp_c DOUBLE PRECISION,
    start_humidity_pct DOUBLE PRECISION,
    end_humidity_pct DOUBLE PRECISION,
    start_outdoor_temp_c DOUBLE PRECISION,
    target_temp_c DOUBLE PRECISION,
    goal_achieved BOOLEAN,
    outcome_summary TEXT NOT NULL DEFAULT '',
    evidence_type TEXT NOT NULL DEFAULT 'measured' CHECK (evidence_type IN ('measured', 'derived', 'estimated')),
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_ventilation_sessions_space_time
    ON ventilation_sessions(space_id, started_at_utc DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uq_ventilation_sessions_active_space
    ON ventilation_sessions(space_id) WHERE ended_at_utc IS NULL;

CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY,
    space_id UUID REFERENCES spaces(id) ON DELETE SET NULL,
    dedup_key TEXT NOT NULL,
    category TEXT NOT NULL CHECK (category IN (
        'ventilation_start', 'ventilation_stop', 'temperature_threshold',
        'sensor_battery_low', 'sensor_stale', 'anomaly', 'insufficient_data', 'report_ready'
    )),
    severity TEXT NOT NULL CHECK (severity IN ('info', 'warning', 'urgent')),
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    reason TEXT NOT NULL,
    recommended_action TEXT NOT NULL DEFAULT '',
    evidence_type TEXT NOT NULL DEFAULT 'derived' CHECK (evidence_type IN ('measured', 'derived', 'estimated', 'forecast')),
    read_at_utc TIMESTAMPTZ,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_notifications_created ON notifications(created_at_utc DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_dedup ON notifications(dedup_key, created_at_utc DESC);

CREATE TABLE IF NOT EXISTS push_subscriptions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL,
    p256dh_key TEXT NOT NULL,
    auth_key TEXT NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, endpoint)
);
