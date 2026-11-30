package main

import (
	"log/slog"
	"os"
)

// cmd/hestia-collector is the standalone ARM64/AMD64 edge collector binary.
// Full Zigbee2MQTT/MQTT ingestion + bounded SQLite WAL offline spooling is
// scheduled for Milestone 2 (see docs/implementation-plan.md).
func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logger.Info("hestia-collector scaffold ready (full MQTT + SQLite WAL spool implemented in Milestone 2)")
}
