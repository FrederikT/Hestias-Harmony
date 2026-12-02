<p align="center">
  <img src="docs/assets/logo.png" alt="Hestia's Harmony Logo" width="180" />
</p>

# Hestia's Harmony

A self-hosted, vendor-neutral indoor climate analytics and explainable ventilation advisor PWA.

## Core Principles

- **Temperature-only baseline:** Works reliably with temperature-only sensors; relative humidity, CO₂, and air quality unlock additional features automatically without empty panels or broken UI.
- **Explainable & deterministic:** Comfort evaluations, ventilation recommendations, and short-term forecasts rely on transparent physical/statistical models—zero runtime generative AI, zero mandatory cloud services.
- **Epistemic clarity:** Measured values, derived calculations, estimates, and forecasts are explicitly distinguished in both API contracts and UI.
- **No device control:** Advisory and alerting only—never actuates heaters, fans, or windows.
- **Modular deployment:** Run split (lightweight ARM64 collector with local SQLite WAL spool on a Raspberry Pi + central server) or all-in-one on a single host via Docker Compose.

## Architecture Overview

| Component | Technology | Responsibility |
|---|---|---|
| **Hestia Core** (`cmd/hestia-core`) | Go 1.27 Modular Monolith | Auth, space/sensor management, idempotent batch ingestion, quality checks, comfort & ventilation domain engines, analytics, reports, REST/OpenAPI + SSE API |
| **Hestia Collector** (`cmd/hestia-collector`) | Go 1.27 (ARM64/AMD64) + SQLite WAL | Lightweight local edge ingestion (Zigbee2MQTT/MQTT or synthetic) with bounded durable offline spooling and idempotent HTTPS forwarding |
| **Database** | PostgreSQL 18 | Partitioned time-series observations, rollup aggregates, calibration provenance, profiles, sessions, notification history |
| **Web App** (`web/`) | React 19, TypeScript, Vite PWA | Responsive light/dark UI, configurable widget dashboards, interactive history charts, kiosk display mode |

## Quick Start (Synthetic Demo Mode)

No physical sensors are required to explore or test Hestia's Harmony:

```bash
cp .env.example .env
docker compose -f deploy/docker-compose.demo.yml up --build
```

The demo profile starts PostgreSQL 18, Hestia Core with the built-in synthetic temperature-only sensor generator, and the React PWA.

## Documentation

- [Implementation Plan](docs/implementation-plan.md)
- [OpenAPI Specification](api/openapi.yaml)
- [Architecture Decision Records (ADRs)](docs/adr/)
- [Optional Persephone's Sentinel Integration (M6)](docs/sentinel-integration.md)
- [Backup & Restore Runbook](docs/backup-restore.md)
- [Resource Benchmarks](docs/benchmarks.md)
- [Agent & Contributor Guidelines](AGENTS.md)

## Security & Privacy

- **Authentication by default:** Single-household authentication (`admin` / `user` with Argon2id password hashing and HttpOnly session cookies) plus individually revocable read-only kiosk display tokens (`htk_...`) and collector ingest tokens (`hct_...`). Hestia's Harmony enforces authentication from Milestone 1 because it supports split-host ingestion, optional remote/Tailscale access, and dedicated wall-display kiosks.
- **Ecosystem comparison (Persephone's Sentinel):** Both applications follow the same security architecture (required session auth + HTTPS reverse proxy for external access, revocable API keys for sensor ingestion); Persephone's Sentinel additionally starts in `LocalTrusted` mode for local LAN development until its Milestone 7 login UI is enabled.
- Zero personal infrastructure data, coordinates, IPs, or secrets in version control.

## License

TBD (Private repository during initial development).
