# ADR 0004: Decoupled Interoperability Boundary for Persephone's Sentinel

- **Status:** Accepted (Provisional Boundary)
- **Date:** 2026-11-30

## Context

Persephone's Sentinel is being developed in parallel, with its final HTTP/JSON sensor ingest contract (Milestone 4 / ADR 0006) not yet finalized. Hestia's Harmony must remain completely independent while preparing a clean optional forwarding path for Milestone 6.

## Decision

1. **Zero Mutual Dependency:**
   - Separate repository, database, deployment, and backups. No shared runtime libraries or direct database access.
2. **Neutral Internal Domain Model:**
   - Hestia Core uses its own vendor- and consumer-neutral observation model (`Observation`, `MetricType`, `Unit`, `QualityStatus`, `CalibrationProvenance`).
3. **Provisional Outbound Port (`internal/outbound`):**
   - An optional, disabled-by-default `ClimateForwarder` interface defines an internal forwarding boundary.
   - Any concrete Sentinel adapter, field mapping, unit normalization, and contract test suite is deferred to Milestone 6 and will only be implemented after Sentinel's finalized ADR 0006, OpenAPI specification, JSON Schema, and example payloads are verified.
   - Forwarding will require explicit per-measurement-point opt-in and will never transmit private household metadata or unapproved sensors.

## Consequences

- **Positive:** Milestones 0–5 proceed at full speed with zero blocking dependency or speculative contract lock-in.
- **Negative:** None; adapter work is cleanly isolated to Milestone 6.
