# Hestia's Harmony — Implementation Plan & Milestone Status

This plan tracks the iterative implementation milestones for Hestia's Harmony from initial foundation through optional external interoperability.

## Milestone Overview

| Milestone | Status | Key Deliverables |
| :--- | :--- | :--- |
| **M0 — Foundation** | Completed | ADRs 0001–0004, `AGENTS.md`, OpenAPI 3.1 contract, Docker Compose profiles (`demo`, `single-host`, `split-core`, `split-collector`), GitHub Actions CI |
| **M1 — Synthetic Temperature-Only Vertical Slice** | Completed | Go 1.27 Modular Monolith, PostgreSQL 18 native range partitioning, Admin/User + Kiosk + Collector auth, idempotent batch ingest, synthetic temperature-only generator, React 19 PWA |
| **M2 — Collector, Calibration, Quality & Dashboards** | Completed | Standalone `hestia-collector` (Zigbee2MQTT/MQTT + bounded SQLite WAL spool), dynamic capabilities, versioned calibration provenance, quality flags, configurable widget dashboards, kiosk mode, time-weighted statistics, CSV export, ARM64 resource benchmarks |
| **M3 — Comfort Profiles, Ventilation Engine, Sessions & Notifications** | Completed | Room/time/seasonal comfort profiles, multi-state explainable comfort evaluation, deterministic ventilation engine (with psychrometrics when humidity is present), manual ventilation sessions with live timer, persistent notification inbox + stdlib VAPID Web Push |
| **M4 — Weather, Pattern Recognition & Forecasts** | Completed | Pluggable weather providers (Open-Meteo + Bright Sky / DWD) with degradation flags, pattern & anomaly detection, estimated ventilation detection (`estimated`), classical 12h forecasts + optimal cooling windows with uncertainty |
| **M5 — Automated Monthly Reports, Retention & Hardening** | Completed | Automated monthly report generator, configurable raw & hourly rollup retention with `GetHistory` rollup fallback, backup/restore runbook |
| **M6 — Optional Persephone's Sentinel Integration** | Completed | Disabled-by-default HTTP/JSON Contract v1.0 outbound adapter (`internal/outbound/sentinel.go`) with per-sensor opt-in, bounded async batching, redirect/HTTPS hardening, and contract tests |
