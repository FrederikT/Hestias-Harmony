# Hestia's Harmony — Reproducible Benchmarks & Resource Measurements

All figures below are directly measured from reproducible commands—never estimated or fabricated.

## Collector SQLite WAL Spool Benchmark (Milestone 2)

- **Command:**
  ```bash
  go test -bench=BenchmarkSpoolEnqueueAndAck -benchmem -benchtime=500x ./internal/collector
  ```
- **Environment:** `golang:1.27` container (`linux/amd64`, Intel Core i7-10700K @ 3.80 GHz)
- **Measured Result (2026-11-30):**
  - `129,893 ns/op` (~7,700 spool enqueue/ack ops/sec)
  - `3,219 B/op`, `60 allocs/op`
- **ARM64 Static Binary Size (`CGO_ENABLED=0 GOOS=linux GOARCH=arm64`):**
  - `hestia-collector`: **16 MB** (pure-Go SQLite WAL via `modernc.org/sqlite`, zero CGO)
- **Configured Edge Container Memory Limit (`deploy/docker-compose.split-collector.yml`):**
  - `64M` (for Raspberry Pi 4B 4 GB reference hardware sharing the host with Zigbee2MQTT/other services).
- **Frontend Production Bundle (`web/`):**
  - `dist/assets/index-*.js`: **77.63 kB gzipped** (`251.93 kB` raw)
  - `dist/assets/index-*.css`: **2.13 kB gzipped** (`7.04 kB` raw)

> Note: Direct on-device Raspberry Pi 4B (ARM64) RSS/CPU telemetry will be appended once hardware testing with the two Zigbee sensors is executed.
