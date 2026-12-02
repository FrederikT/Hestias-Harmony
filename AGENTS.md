# AGENTS.md — Hestia's Harmony

## Project Overview
**Hestia's Harmony** is a self-hosted, vendor-neutral indoor climate analytics and deterministic ventilation advisor PWA.
- **Backend & Collector:** Go (modular monolith in `cmd/hestia-core` + standalone ARM64/AMD64 collector in `cmd/hestia-collector`, SQLite WAL spool only for the collector).
- **Database:** PostgreSQL 18 (native partitioning, no TimescaleDB dependency).
- **Frontend:** React 19 + TypeScript + Vite installable PWA in `web/`.
- **Language Policy:** All source code, comments, technical documentation, ADRs, OpenAPI specs, and Conventional Commits MUST be in **English**.

## Architectural Boundaries (Non-Negotiable)
1. **No physical device control:** Hestia's Harmony produces explainable recommendations and alerts only. Never add actuator control (valves, fans, windows, HVAC).
2. **No runtime generative AI:** All comfort evaluations, ventilation rules, anomaly detection, and forecasts MUST be deterministic, classical, explainable, and free of LLM/cloud-AI dependencies.
3. **Temperature-only baseline:** Temperature is the sole mandatory metric. Every feature, API response, and UI view MUST degrade cleanly when humidity, CO2, air quality, or weather data are absent.
4. **Epistemic honesty:** Always distinguish `measured`, `derived`, `estimated`, and `forecast` data. Never claim verified ventilation, window-open state, oxygen quality, or mold presence from temperature alone.
5. **Zone integrity:** Measurement points have an explicit zone type (`indoor`, `sheltered_outdoor`, `outdoor`). Outdoor and sheltered outdoor sensors MUST NEVER leak into indoor averages or indoor ventilation rules.
6. **Persephone's Sentinel independence:** Zero shared database, zero shared runtime library, zero hard dependency. Any future integration lives strictly behind an optional, disabled-by-default outbound adapter port (`internal/outbound`).
7. **Privacy & Open-Source hygiene:** Never commit personal room names from private homes, real addresses, coordinates, IPs, hostnames, logs, real sensor dumps, or secrets. Use synthetic fixtures only.

## Repository Layout
```text
cmd/
  hestia-core/        # Modular monolith server (Ingest, Domain, Analytics, Web API, SSE)
  hestia-collector/   # Lightweight edge collector (MQTT/Synthetic -> SQLite WAL spool -> HTTPS)
internal/
  config/             # Environment-based configuration (no hardcoded hosts/secrets)
  auth/               # Single-household auth, Argon2id, sessions, revocable collector & kiosk tokens
  domain/             # Core neutral models (spaces, sensors, observations, comfort, ventilation)
  ingest/             # Authenticated, idempotent batch ingestion & quality flagging
  storage/            # PostgreSQL repositories & embedded SQL migrations
  synthetic/          # Deterministic synthetic climate data generator for demo & E2E tests
  api/                # REST + OpenAPI handlers, SSE live stream, middleware
  collector/          # Edge collector SQLite WAL spool, Zigbee2MQTT adapter, HTTPS forwarder
  weather/            # Pluggable external weather providers (Open-Meteo, Bright Sky / DWD)
  analytics/          # Classical deterministic trend, anomaly, and 12h forecast engine
  reports/            # Automated monthly climate report generator
  push/               # Pure-stdlib RFC 8291/8292 VAPID Web Push dispatcher
  outbound/           # Optional disabled-by-default outbound adapter port (Persephone's Sentinel v1.0)
api/
  openapi.yaml        # Authoritative OpenAPI 3.1 contract
migrations/           # Versioned PostgreSQL SQL migrations
web/                  # React 19 + TypeScript + Vite PWA
docs/
  adr/                # Architecture Decision Records
  implementation-plan.md
deploy/               # Docker Compose profiles (single-host, split-core, split-collector, demo)
```

## Build, Test & Verification Commands
- **Go unit tests:** `go test -race ./...`
- **Go vet & build:** `go vet ./...` and `go build ./cmd/hestia-core` / `go build ./cmd/hestia-collector`
- **Frontend typecheck & build:** `cd web && npm run typecheck && npm run build`
- **Frontend unit tests:** `cd web && npm test -- --run`
- **Security checks:** `govulncheck ./...` and `cd web && npm audit --omit=dev`

## Conventions
- Follow Clean Code, SOLID, SRP, KISS, DRY, and YAGNI.
- Use **Conventional Commits** (`feat:`, `fix:`, `docs:`, `chore:`, `test:`, `refactor:`, `ci:`).
- Store all timestamps in UTC (`TIMESTAMPTZ`); evaluate schedules and calendar boundaries in the configured IANA time zone.
- Never overwrite raw sensor values on calibration changes; preserve `raw_value`, `corrected_value`, and calibration provenance.
- Never commit or push without explicit user authorization.
