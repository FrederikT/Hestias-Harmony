# Optional Persephone's Sentinel Integration (Milestone 6)

Hestia's Harmony and Persephone's Sentinel are **completely independent applications** (ADR 0004). They share no database, no runtime library, and no hard dependency.

When explicitly enabled, Hestia Core can optionally forward climate observations from opted-in sensors to Persephone's Sentinel over its versioned HTTP/JSON Sensor Ingest Contract v1.0 (`POST /api/v1/sensors/readings`, Sentinel ADR 0006).

## Design & Safety Guarantees

- **Disabled by default:** `HESTIA_SENTINEL_ENABLED=false` uses `outbound.NoopForwarder` with zero network traffic.
- **Explicit per-sensor opt-in:** Even when globally enabled, a sensor's readings are only forwarded if an admin enables `sentinelForwardEnabled` on that sensor (`PUT /api/v1/sensors/{sensorId}/forwarding` or the Sensors & Calibration panel).
- **Non-blocking & failure-isolated:** Forwarding runs asynchronously from a bounded in-memory queue (`2000` readings max) with batching (`<= 500` items and `<= 256 KiB` per request) and exponential backoff retries on `5xx`/`429`/network errors. A Sentinel outage never blocks or fails Hestia's own sensor ingestion.
- **Strict contract compliance:**
  - Envelope: `schemaVersion: "1.0"`, `sourceSystem` matching `^[a-z0-9][a-z0-9._-]{0,63}$`, `readings: [...]`.
  - Mapped metrics:
    - `temperature` -> `air_temperature` (`unit: "C"`, `valueKind: "physical"`)
    - `relative_humidity` -> `relative_humidity` (`unit: "%"`, `valueKind: "physical"`)
    - `co2` -> `co2` (`unit: "ppm"`, `valueKind: "physical"`)
  - Unsupported metrics (e.g. `air_quality`, `voc`) are skipped cleanly without sending invalid enum values.
  - Authentication: `X-Api-Key` header (minimum 16 characters over HTTPS in production; never logged or returned in status endpoints).

## Configuration

Set the following environment variables on `hestia-core`:

```env
HESTIA_SENTINEL_ENABLED=true
HESTIA_SENTINEL_URL=https://sentinel.example.invalid
HESTIA_SENTINEL_API_KEY=<your-sentinel-api-key>
HESTIA_SENTINEL_SOURCE_SYSTEM=hestias-harmony
HESTIA_SENTINEL_ALLOW_INSECURE_HTTP=false
```

Then enable forwarding for individual sensors via the Admin UI (**Sensors & Calibration**) or:

```bash
PUT /api/v1/sensors/{sensorId}/forwarding
Content-Type: application/json

{
  "sentinelForwardEnabled": true,
  "sentinelExternalDeviceId": "optional-override-id-in-sentinel"
}
```

Operational telemetry (batch counts, Sentinel `accepted`/`ignored`/`unknownSensors` counters, queue depth, last error — never credentials) is available to admins at `GET /api/v1/integrations/sentinel/status`.
