-- Hestia's Harmony — Milestone 2 Schema: Configurable Widget Dashboards (FR-012, FR-013)

CREATE TABLE IF NOT EXISTS dashboards (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    widgets_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at_utc TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
