<p align="center">
  <img src="docs/assets/logo.png" alt="Hestia's Harmony Logo" width="180" />
</p>

<h1 align="center">Hestia's Harmony</h1>

<p align="center">
  <strong>Self-hosted, vendor-neutral indoor climate analytics and explainable ventilation advisor PWA.</strong>
</p>

<p align="center">
  Go 1.27 &middot; PostgreSQL 18 &middot; React 19 &middot; TypeScript &middot; SQLite WAL Edge Spool &middot; Zero Runtime AI
</p>

<p align="center">
  <a href="https://frederikt.github.io/Hestias-Harmony/"><strong>Live Interactive Demo (GitHub Pages)</strong></a>
  &middot;
  <a href="#quick-start-synthetic-demo-mode">Docker Quick Start</a>
  &middot;
  <a href="docs/adr/README.md">Architecture Decisions</a>
  &middot;
  <a href="api/openapi.yaml">OpenAPI 3.1</a>
</p>

---

## Why Hestia's Harmony?

Most smart-home dashboards either lock you into a vendor cloud, require complex YAML tinkering, or display raw numbers without actionable guidance. **Hestia's Harmony** turns any indoor/outdoor temperature (and optional humidity, CO₂, or air-quality) sensors into transparent, deterministic comfort analysis and ventilation advice—running completely on your own hardware.

### Core Principles

- **Temperature-only baseline:** Works reliably with temperature-only sensors. Relative humidity, CO₂, and air quality unlock psychrometrics, dehumidification, and air-quality rules automatically—never empty panels or broken UI.
- **Deterministic & explainable:** Comfort states, ventilation recommendations, anomaly detection, and 12-hour forecasts use transparent physical and classical statistical models—**zero runtime generative AI** and **zero mandatory cloud services**.
- **Epistemic clarity:** Every reading and calculation explicitly distinguishes `measured`, `derived`, `estimated`, and `forecast` data.
- **Advisory only (no actuator control):** Produces explainable recommendations and alerts; never controls valves, fans, windows, or HVAC equipment.
- **Strict zone integrity:** Every measurement space is explicitly typed as `indoor`, `sheltered_outdoor`, or `outdoor`. Outdoor and patio sensors never leak into indoor averages or indoor ventilation rules.
- **Bilingual & accessible UI:** Installable React 19 PWA with **German (`DE`) and English (`EN`)** switching, warm Light & Dark themes (WCAG 2.2 AA), configurable widget dashboards, and a read-only wall-display kiosk mode.

---

## Key Features

- **Live Climate Overview & SSE Streaming:** Real-time room cards with indoor/outdoor deltas, comfort badges, explainable ventilation advice, and instant Server-Sent Events updates.
- **Psychrometrics & Ventilation Engine:** Computes dew point, absolute humidity, and vapor-pressure deficit when humidity sensors are present; surfaces goal conflicts (e.g., cooling vs. humid outdoor air) transparently.
- **Manual Ventilation Sessions:** Live timer with before/after temperature & humidity outcome tracking.
- **Interactive History & CSV Export:** Time-weighted averages with gap awareness, 24h / 7d / 30d / 365d views, hourly rollup fallback beyond raw retention, and formula-injection-safe RFC 4180 CSV export.
- **Classical Short-Term Forecasts & Patterns:** Deterministic trend + diurnal 12h forecasts with explicit uncertainty bands, anomaly detection, estimated ventilation phases, and optional Open-Meteo or Bright Sky (DWD) cooling-window discovery.
- **Automated Monthly Reports & Retention:** Scheduled calendar-month summaries (marking incomplete data and missing metrics explicitly) alongside transactional hourly rollups and configurable retention policies.
- **Notifications & Web Push:** Persistent alert inbox with hysteresis/cooldown, room quiet hours, and optional pure-stdlib RFC 8291/8292 VAPID Web Push delivery.
- **Resilient Edge Collector (`hestia-collector`):** Lightweight ARM64/AMD64 binary consuming Zigbee2MQTT/MQTT (or synthetic data) with a bounded SQLite WAL offline spool and idempotent HTTPS batch delivery.
- **Optional Persephone's Sentinel Interoperability:** Completely independent by default; optionally forwards opted-in sensor readings via Sentinel's versioned HTTP/JSON v1.0 contract ([docs/sentinel-integration.md](docs/sentinel-integration.md)).

---

## Architecture Overview

| Component | Technology | Responsibility |
| :--- | :--- | :--- |
| **Hestia Core** (`cmd/hestia-core`) | Go 1.27 Modular Monolith | Auth, spaces & sensors, calibration provenance, idempotent ingest, comfort & ventilation engines, forecasts, reports, VAPID Web Push, REST + OpenAPI 3.1 + SSE |
| **Hestia Collector** (`cmd/hestia-collector`) | Go 1.27 (ARM64/AMD64) + SQLite WAL | Edge ingestion (Zigbee2MQTT/MQTT or synthetic) with bounded durable offline spooling and idempotent HTTPS forwarding |
| **Database** | PostgreSQL 18 | Native monthly range-partitioned observations, hourly rollups, calibration provenance, comfort profiles, sessions, reports |
| **Web App** (`web/`) | React 19, TypeScript, Vite PWA | Responsive DE/EN Light/Dark UI, configurable dashboards, interactive charts, wall-display kiosk mode |

---

## Quick Start (Synthetic Demo Mode)

Try the browser-only interactive preview immediately at **[frederikt.github.io/Hestias-Harmony](https://frederikt.github.io/Hestias-Harmony/)**, or run the full stack locally (Go backend + PostgreSQL 18 + edge collector) with **no physical sensors required**:

```bash
cp .env.example .env
docker compose --env-file .env -f deploy/docker-compose.demo.yml up -d --build
```

Open **`http://localhost:8080`** in your browser *(if port `8080` is already in use, set `HESTIA_WEB_PORT=8090` before starting)*.

- **Default demo credentials:** `admin` / `demo-admin-password-123` *(or the `HESTIA_BOOTSTRAP_ADMIN_PASSWORD` configured in `.env`)*
- Stop the demo stack with: `docker compose -f deploy/docker-compose.demo.yml down`

### Deployment Profiles

| Profile | Compose File | Use Case |
| :--- | :--- | :--- |
| **Synthetic Demo** | [deploy/docker-compose.demo.yml](deploy/docker-compose.demo.yml) | Evaluation & portfolio demo with built-in synthetic temperature-only sensors |
| **Single-Host (All-in-One)** | [deploy/docker-compose.single-host.yml](deploy/docker-compose.single-host.yml) | Core, PostgreSQL 18, Web PWA, and Collector on a single Raspberry Pi 4B (4 GB) or homeserver |
| **Split Core** | [deploy/docker-compose.split-core.yml](deploy/docker-compose.split-core.yml) | Central server/homeserver running PostgreSQL 18, Core, and Web PWA |
| **Split Collector** | [deploy/docker-compose.split-collector.yml](deploy/docker-compose.split-collector.yml) | Lightweight Raspberry Pi edge node with SQLite WAL offline spool forwarding to Split Core over HTTPS |

> **Collector bootstrap note:** In `single-host` and `split-collector` deployments, first start Core, sign in as `admin`, mint a collector token via `POST /api/v1/tokens/collectors`, set `HESTIA_COLLECTOR_TOKEN` (and `HESTIA_MQTT_BROKER_URL` or `HESTIA_COLLECTOR_SOURCE=synthetic`) in `.env`, and then start `hestia-collector`.

---

## Security & Privacy

- **Authentication by default:** Single-household authentication (`admin` / `user` with Argon2id password hashing and `HttpOnly` session cookies), individually revocable read-only kiosk display tokens (`htk_...`), and individually revocable collector ingest tokens (`hct_...`). Authentication is enforced by default to support split-host ingestion, optional remote/Tailscale access, and dedicated wall-display kiosks.
- **Hardened HTTP & outbound safety:** Strict CSP and security headers, CSRF origin/fetch-site protection on mutations, Argon2id concurrency limiting + login rate limiting, SSRF & DNS-rebinding guards on Web Push endpoints, and redirect blocking on outbound API-key/VAPID requests.
- **Ecosystem independence:** Designed to coexist cleanly alongside independent self-hosted tools such as *Persephone's Sentinel* with zero shared database or runtime coupling.
- **Vulnerability reporting:** See [SECURITY.md](SECURITY.md).

---

## Documentation

- [OpenAPI 3.1 Specification](api/openapi.yaml)
- [Architecture Decision Records (ADRs)](docs/adr/README.md)
- [Implementation Plan & Milestone Status](docs/implementation-plan.md)
- [Optional Persephone's Sentinel Integration](docs/sentinel-integration.md)
- [Backup & Restore Runbook](docs/backup-restore.md)
- [Resource Benchmarks (ARM64 / SQLite WAL)](docs/benchmarks.md)
- [Contributing Guide](CONTRIBUTING.md)

---

## Development & Verification

```bash
# Backend tests (with race detector) & vet
go vet ./...
go test -race ./...

# Frontend typecheck, unit tests & production PWA build
cd web && npm ci && npm run typecheck && npm test -- --run && npm run build

# Security checks
govulncheck ./...
cd web && npm audit --omit=dev
```

---

## License

This project is licensed under the [MIT License](LICENSE).
