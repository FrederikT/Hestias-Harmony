package collector_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/collector"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
)

func TestUC06_OfflineSpoolAndIdempotentRecovery(t *testing.T) {
	ctx := context.Background()
	spoolPath := filepath.Join(t.TempDir(), "spool.db")
	spool, err := collector.OpenSpool(spoolPath, 1024*1024)
	if err != nil {
		t.Fatalf("OpenSpool: %v", err)
	}
	defer spool.Close()

	var backendOnline atomic.Bool
	var received []ingest.BatchItem

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hct_test_token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !backendOnline.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var req ingest.BatchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received = append(received, req.Observations...)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"accepted":5,"duplicates":0,"rejected":0}`))
	}))
	defer ts.Close()

	fwd, err := collector.NewForwarder(spool, collector.ForwarderConfig{
		TargetURL:  ts.URL,
		Token:      "hct_test_token",
		HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("NewForwarder: %v", err)
	}

	// Simulate outage: enqueue 5 readings with distinct historical timestamps.
	base := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	for i := 0; i < 5; i++ {
		extID := "evt-" + string(rune('a'+i))
		if err := spool.Enqueue(ctx, "zigbee2mqtt", ingest.BatchItem{
			ExternalReadingID: &extID,
			ExternalDeviceID:  "zb-living",
			ObservedAtUTC:     base.Add(time.Duration(i) * time.Minute),
			MetricType:        string(domain.MetricTemperature),
			RawValue:          21.0 + float64(i)*0.2,
			Unit:              "°C",
			Availability:      "online",
		}); err != nil {
			t.Fatalf("Enqueue %d: %v", i, err)
		}
	}

	// Flush while backend is offline -> must fail and keep all 5 items in spool.
	if _, err := fwd.FlushOnce(ctx); err == nil {
		t.Fatal("expected flush error while backend is offline")
	}
	st, err := spool.Stats(ctx)
	if err != nil || st.PendingCount != 5 {
		t.Fatalf("expected 5 pending items during outage, got %+v err=%v", st, err)
	}

	// Backend recovers -> flush must deliver all 5 preserving original timestamps.
	backendOnline.Store(true)
	flushed, err := fwd.FlushOnce(ctx)
	if err != nil {
		t.Fatalf("FlushOnce after recovery: %v", err)
	}
	if flushed != 5 || len(received) != 5 {
		t.Fatalf("expected 5 flushed items, got flushed=%d received=%d", flushed, len(received))
	}
	for i, item := range received {
		want := base.Add(time.Duration(i) * time.Minute)
		if !item.ObservedAtUTC.Equal(want) {
			t.Fatalf("item %d timestamp mutated: got %v want %v", i, item.ObservedAtUTC, want)
		}
	}

	stAfter, err := spool.Stats(ctx)
	if err != nil || stAfter.PendingCount != 0 {
		t.Fatalf("expected empty spool after recovery, got %+v err=%v", stAfter, err)
	}
}

func TestSpoolBoundedFIFOEviction(t *testing.T) {
	ctx := context.Background()
	spoolPath := filepath.Join(t.TempDir(), "bounded.db")
	// Realistic 128 KiB floor with explicit 10-row ceiling verifies exact FIFO eviction without wiping all rows.
	spool, err := collector.OpenSpoolWithMaxRows(spoolPath, 128*1024, 10)
	if err != nil {
		t.Fatalf("OpenSpoolWithMaxRows: %v", err)
	}
	defer spool.Close()

	now := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 20; i++ {
		if err := spool.Enqueue(ctx, "zigbee2mqtt", ingest.BatchItem{
			ExternalDeviceID: "zb-1",
			ObservedAtUTC:    now.Add(time.Duration(i) * time.Second),
			MetricType:       "temperature",
			RawValue:         20.0 + float64(i),
			Unit:             "°C",
		}); err != nil {
			t.Fatalf("Enqueue %d: %v", i, err)
		}
	}

	st, err := spool.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.PendingCount != 10 || st.DroppedCount != 10 {
		t.Fatalf("expected exactly 10 pending and 10 dropped rows, got %+v", st)
	}
	// Verify oldest 10 were evicted and newest 10 (values 30..39) remain.
	batch, err := spool.PeekBatch(ctx, 10)
	if err != nil || len(batch) != 10 || batch[0].Item.RawValue != 30.0 {
		t.Fatalf("expected newest items starting at 30.0, got len=%d first=%+v err=%v", len(batch), batch[0].Item.RawValue, err)
	}
}

func TestZigbee2MQTTParser_CapabilitiesAndAvailability(t *testing.T) {
	p := collector.NewZigbee2MQTTParser("zigbee2mqtt")
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	// Bridge messages must be ignored.
	if items := p.ParseMessage("zigbee2mqtt/bridge/state", []byte(`{"state":"online"}`), now); len(items) != 0 {
		t.Fatalf("expected bridge topic ignored, got %d items", len(items))
	}

	// Availability message updates cached state.
	p.ParseMessage("zigbee2mqtt/sensor_a/availability", []byte(`{"state":"online"}`), now)

	// Temperature-only sensor produces exactly 1 reading.
	tempOnly := p.ParseMessage("zigbee2mqtt/sensor_a", []byte(`{"temperature":21.3,"battery":87}`), now)
	if len(tempOnly) != 1 || tempOnly[0].MetricType != "temperature" || tempOnly[0].RawValue != 21.3 {
		t.Fatalf("unexpected temp-only parse: %+v", tempOnly)
	}
	if tempOnly[0].BatteryPercent == nil || *tempOnly[0].BatteryPercent != 87 {
		t.Fatalf("expected battery 87, got %v", tempOnly[0].BatteryPercent)
	}

	// Multi-metric sensor produces temperature + humidity + co2 + air_quality + voc without collision.
	multi := p.ParseMessage("zigbee2mqtt/sensor_b", []byte(`{"temperature":22.1,"humidity":49.5,"co2":610,"aqi":42,"voc":180}`), now)
	if len(multi) != 5 {
		t.Fatalf("expected 5 distinct metrics for multi-sensor, got %d", len(multi))
	}
	seenMetrics := map[string]bool{}
	for _, it := range multi {
		seenMetrics[it.MetricType] = true
	}
	if !seenMetrics["air_quality"] || !seenMetrics["voc"] {
		t.Fatalf("expected distinct air_quality and voc metrics, got %+v", seenMetrics)
	}
}

func TestForwarderEnforcesHTTPSForNonLoopback(t *testing.T) {
	spool, err := collector.OpenSpool(filepath.Join(t.TempDir(), "s.db"), 1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	defer spool.Close()

	if _, err := collector.NewForwarder(spool, collector.ForwarderConfig{
		TargetURL: "http://climate.example.invalid/api/v1/ingest/batch",
		Token:     "hct_abc",
	}); err == nil {
		t.Fatal("expected error when using plaintext http:// for non-loopback target")
	}

	if _, err := collector.NewForwarder(spool, collector.ForwarderConfig{
		TargetURL: "https://climate.example.invalid/api/v1/ingest/batch",
		Token:     "hct_abc",
	}); err != nil {
		t.Fatalf("expected https:// target to succeed, got %v", err)
	}
}

func BenchmarkSpoolEnqueueAndAck(b *testing.B) {
	ctx := context.Background()
	spool, err := collector.OpenSpool(filepath.Join(b.TempDir(), "bench.db"), 64*1024*1024)
	if err != nil {
		b.Fatal(err)
	}
	defer spool.Close()

	now := time.Now().UTC()
	item := ingest.BatchItem{
		ExternalDeviceID: "bench-sensor",
		ObservedAtUTC:    now,
		MetricType:       "temperature",
		RawValue:         21.5,
		Unit:             "°C",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := spool.Enqueue(ctx, "zigbee2mqtt", item); err != nil {
			b.Fatal(err)
		}
		if (i+1)%50 == 0 {
			recs, err := spool.PeekBatch(ctx, 50)
			if err != nil {
				b.Fatal(err)
			}
			ids := make([]int64, len(recs))
			for j, r := range recs {
				ids[j] = r.ID
			}
			if err := spool.Ack(ctx, ids); err != nil {
				b.Fatal(err)
			}
		}
	}
}
