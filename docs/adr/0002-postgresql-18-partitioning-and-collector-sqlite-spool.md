# ADR 0002: PostgreSQL 18 Partitioning & Collector SQLite WAL Spool

- **Status:** Accepted
- **Date:** 2026-11-30

## Context

The system requires multi-year retention of climate time-series data (FR-035, NFR-008), configurable downsampling, irregular Zigbee reporting support (time-weighted aggregations), idempotent late-arriving data ingestion (NFR-007), calibration provenance (FR-009), and resilient local offline buffering on a Raspberry Pi.

## Decision

1. **Central Database — PostgreSQL 18 (No TimescaleDB):**
   - Plain PostgreSQL 18 is the sole central database for both split and single-host deployments.
   - `observations` uses native PostgreSQL range partitioning by `observed_at_utc` (monthly partitions) with composite index `(sensor_id, observed_at_utc DESC)` and unique idempotency constraint `(collector_id, external_reading_id)` where provided, plus deduplication index `(sensor_id, metric_type, observed_at_utc)`.
   - Downsampling and retention are implemented via rollup tables (`observation_rollups_hourly`, `observation_rollups_daily`) and scheduled retention jobs—avoiding TimescaleDB's Timescale License (TSL) restrictions for compression and continuous aggregates.
2. **Local Collector Spool — SQLite WAL:**
   - `hestia-collector` uses an embedded pure-Go SQLite database in WAL mode strictly as a bounded, durable FIFO offline spool on disk (`HESTIA_COLLECTOR_SPOOL_MAX_BYTES`).
   - When the spool hits its byte ceiling, oldest records are dropped deterministically and a counter/alert metric is recorded so potential data loss is transparent.
3. **Timestamps & Calibration Provenance:**
   - All timestamps are persisted in UTC (`TIMESTAMPTZ`). Calendar boundaries and room schedules are evaluated in the configured IANA time zone.
   - `raw_value` is immutable; `corrected_value` and `calibration_id` are stored alongside it so offset changes never rewrite historical raw measurements.

## Consequences

- **Positive:** Single central SQL dialect (zero dual-DB maintenance); fully open-source PostgreSQL license; crash-safe offline collector buffering with bounded disk usage.
- **Negative:** Partition lifecycle management and rollup refresh must be owned by Hestia Core's scheduler (straightforward SQL maintenance tasks).
