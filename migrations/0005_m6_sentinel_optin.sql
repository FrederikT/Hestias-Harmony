-- Milestone 6: Optional per-sensor opt-in for Persephone's Sentinel HTTP/JSON outbound forwarding.
-- Zero shared tables or foreign keys; disabled by default on all sensors.

ALTER TABLE sensors
  ADD COLUMN IF NOT EXISTS sentinel_forward_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS sentinel_external_device_id TEXT;
