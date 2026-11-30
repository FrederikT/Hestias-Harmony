# ADR 0001: Modular Monolith Architecture & Go 1.27 / React 19 Stack

- **Status:** Accepted
- **Date:** 2026-11-30

## Context

Hestia's Harmony must support both split deployment (lightweight collector on a Raspberry Pi 4B with 4 GB RAM sharing the host with other services + central server) and single-host deployment (all components on one host), without changing domain logic (NFR-001–NFR-005, NFR-010). All analytics, comfort evaluations, ventilation rules, and forecasts must be deterministic and explainable without runtime generative AI.

## Decision

1. **Single Backend & Collector Language — Go 1.27:**
   - `cmd/hestia-core` is implemented as a **Modular Monolith** with strict internal package boundaries (`auth`, `domain`, `ingest`, `storage`, `analytics`, `weather`, `notifications`, `reports`, `api`, `outbound`).
   - `cmd/hestia-collector` is a standalone, cross-compiled (ARM64/AMD64) Go binary from the same repository.
   - No separate Python analytics service and no microservices architecture unless concrete, measured workloads justify extraction later.
2. **Frontend — React 19 + TypeScript + Vite PWA:**
   - Installable Progressive Web App with responsive custom design system (light/dark modes), configurable widget dashboards, interactive time-series charts, and wall-display kiosk mode.
3. **API & Live Transport:**
   - REST + OpenAPI 3.1 for CRUD, queries, and ingestion.
   - Server-Sent Events (SSE) with polling fallback for live updates.

## Consequences

- **Positive:** One backend language across server and edge collector; tiny static ARM64 binaries (~15–30 MB RAM for collector); atomic database transactions; simple Docker Compose deployments.
- **Negative:** Statistical/forecasting routines must be written and tested in Go rather than pulled from Python ML packages (acceptable because classical deterministic methods are simple, transparent, and fast in Go).
