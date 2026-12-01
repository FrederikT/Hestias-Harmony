-- Hestia's Harmony — Milestone 5 Schema:
-- Automated Monthly Climate Reports (FR-046, FR-047) & Configurable Retention Policies (FR-035, NFR-008).

CREATE TABLE IF NOT EXISTS monthly_reports (
    id UUID PRIMARY KEY,
    year INTEGER NOT NULL CHECK (year >= 2000 AND year <= 2200),
    month INTEGER NOT NULL CHECK (month >= 1 AND month <= 12),
    timezone TEXT NOT NULL,
    payload_json JSONB NOT NULL,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (year, month)
);
CREATE INDEX IF NOT EXISTS idx_monthly_reports_period ON monthly_reports(year DESC, month DESC);

CREATE TABLE IF NOT EXISTS retention_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    raw_retention_days INTEGER NOT NULL DEFAULT 730 CHECK (raw_retention_days >= 30 AND raw_retention_days <= 36500),
    rollup_retention_days INTEGER NOT NULL DEFAULT 3650 CHECK (rollup_retention_days >= 365 AND rollup_retention_days <= 36500),
    updated_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (rollup_retention_days >= raw_retention_days)
);

INSERT INTO retention_settings (id, raw_retention_days, rollup_retention_days)
VALUES (1, 730, 3650)
ON CONFLICT (id) DO NOTHING;
