# Hestia's Harmony — Implementation Plan

This plan maps the complete, authoritative product scope (`Anforderungskatalog_v0.5.md`, all confirmed `MUSS` requirements) into iterative, verifiable milestones without reducing the target scope.

## Milestone Overview

| Milestone | Scope | Key Deliverables | Verification Gate |
|---|---|---|---|
| **M0 — Foundation** | Repo setup, architecture baseline, CI/CD | ADRs 0001–0004, `AGENTS.md`, OpenAPI 3.1 skeleton, Docker Compose profiles (`demo`, `single-host`, `split-core`, `split-collector`), GitHub Actions CI | Lint, security scan workflow, reproducible config |
| **M1 — Synthetic Temperature-Only Vertical Slice** | FR-001–005, FR-011, FR-014, FR-031–032, NFR-007, NFR-011 | Go Modular Monolith, PostgreSQL 18 schema + partitioning, auth (Admin/User + Kiosk + Collector tokens), idempotent batch ingest, synthetic temperature-only generator, React 19 PWA (live cards, indoor/outdoor comparison, interactive history, light/dark mode) | **UC-01** E2E + unit/integration/security tests |
| **M2 — Collector, Calibration, Quality & Configurable Dashboards (MVP V1)** | FR-006–010, FR-012–015, FR-033–035, NFR-002–011, NFR-014 | Standalone `hestia-collector` (Zigbee2MQTT/MQTT + SQLite WAL bounded spool), dynamic capabilities, calibration provenance, quality flags, widget dashboard builder, kiosk mode, time-weighted statistics, CSV export, Raspberry Pi 4B resource benchmark | **UC-05, UC-06, UC-08** + collector resilience tests |
| **M3 — Comfort Profiles, Ventilation Engine, Sessions & Notifications** | FR-016–027, FR-029–030, FR-040–043 | Room/time/seasonal comfort profiles, multi-state explainable comfort evaluation, deterministic ventilation engine (incl. psychrometrics when RH is present), manual ventilation sessions with live timer & effect tracking, VAPID Web Push + persistent inbox + hysteresis/quiet hours | **UC-02, UC-03** + psychrometric & hysteresis tests |
| **M4 — Weather, Pattern Recognition & Forecasts** | FR-023, FR-028, FR-036–039, FR-044–045, NFR-009 | Pluggable `WeatherProvider` (Open-Meteo + Bright Sky) with degradation flags, pattern/anomaly detection, estimated ventilation detection (labeled as estimated), classical short-term forecasts + optimal ventilation windows with uncertainty | **UC-04** + forecast baseline comparison (MAE/RMSE) |
| **M5 — Automated Monthly Reports, Retention & Hardening** | FR-019, FR-035, FR-046–047, NFR-008, NFR-011–013 | Automated monthly report generator + notification, configurable retention & rollup downsampling, backup/restore runbook + automated restore test, full security/privacy review before any public release | **UC-07** + restore & security audit |
| **M6 — Optional Persephone's Sentinel Integration** | Optional external integration | Implement Sentinel outbound HTTP/JSON adapter *only after* verifying finalized ADR 0006, OpenAPI, JSON Schema, and example payloads; opt-in per measurement point | Independent contract & compatibility tests |
