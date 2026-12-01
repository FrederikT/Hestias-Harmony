package outbound

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

func TestSentinelForwarder_ContractComplianceAndOptIn(t *testing.T) {
	var receivedHeaderKey string
	var receivedPath string
	var receivedRaw map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaderKey = r.Header.Get("X-Api-Key")
		receivedPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&receivedRaw); err != nil {
			t.Errorf("decode body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accepted":0,"duplicates":0,"ignored":2,"conflicts":0,"rejected":0,"unknownSensors":0}`))
	}))
	defer srv.Close()

	fwd, err := NewSentinelForwarder(SentinelConfig{
		Enabled:           true,
		BaseURL:           srv.URL,
		APIKey:            "secret-test-key-at-least-16-chars",
		SourceSystem:      "hestias-harmony",
		AllowInsecureHTTP: true,
		FlushInterval:     time.Hour,
		MaxBatchSize:      10,
	})
	if err != nil {
		t.Fatalf("NewSentinelForwarder: %v", err)
	}

	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	space := domain.Space{ID: uuid.New(), Name: "Living Room", ZoneType: domain.ZoneIndoor}

	// Sensor NOT opted in -> must never be forwarded.
	optedOutSensor := domain.Sensor{
		ID:                     uuid.New(),
		ExternalDeviceID:       "sensor-opted-out",
		Availability:           "online",
		SentinelForwardEnabled: false,
	}
	_ = fwd.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricTemperature,
		CorrectedValue: 21.5,
		Unit:           "°C",
		QualityStatus:  domain.QualityOK,
		ObservedAtUTC:  now,
	}, optedOutSensor, space)

	// Sensor opted in with custom Sentinel device ID override.
	overrideID := "sentinel-plant-zone-01"
	optedInSensor := domain.Sensor{
		ID:                       uuid.New(),
		ExternalDeviceID:         "z2m-0x01",
		Availability:             "online",
		SentinelForwardEnabled:   true,
		SentinelExternalDeviceID: &overrideID,
	}

	// Temperature -> air_temperature (C, physical)
	_ = fwd.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricTemperature,
		RawValue:       21.0,
		CorrectedValue: 21.4,
		Unit:           "°C",
		QualityStatus:  domain.QualityOK,
		ObservedAtUTC:  now,
	}, optedInSensor, space)

	// Relative humidity -> relative_humidity (%, physical)
	_ = fwd.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricRelativeHumidity,
		RawValue:       48.0,
		CorrectedValue: 48.0,
		Unit:           "%",
		QualityStatus:  domain.QualitySpike,
		ObservedAtUTC:  now,
	}, optedInSensor, space)

	// VOC -> not in Sentinel v1.0 enum, must be skipped cleanly.
	_ = fwd.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricVOC,
		CorrectedValue: 120,
		Unit:           "ppb",
		QualityStatus:  domain.QualityOK,
		ObservedAtUTC:  now,
	}, optedInSensor, space)

	fwd.FlushOnce(context.Background())

	if receivedPath != "/api/v1/sensors/readings" {
		t.Fatalf("unexpected path: %s", receivedPath)
	}
	if receivedHeaderKey != "secret-test-key-at-least-16-chars" {
		t.Fatalf("expected X-Api-Key header to be sent")
	}
	if receivedRaw["schemaVersion"] != "1.0" {
		t.Fatalf("expected schemaVersion 1.0, got %v", receivedRaw["schemaVersion"])
	}
	if receivedRaw["sourceSystem"] != "hestias-harmony" {
		t.Fatalf("expected sourceSystem hestias-harmony, got %v", receivedRaw["sourceSystem"])
	}
	readings, ok := receivedRaw["readings"].([]any)
	if !ok || len(readings) != 2 {
		t.Fatalf("expected exactly 2 forwarded readings, got %v", receivedRaw["readings"])
	}
	first := readings[0].(map[string]any)
	if first["externalDeviceId"] != "sentinel-plant-zone-01" || first["metric"] != "air_temperature" || first["unit"] != "C" || first["valueKind"] != "physical" || first["quality"] != "valid" {
		t.Fatalf("unexpected first reading: %+v", first)
	}
	second := readings[1].(map[string]any)
	if second["metric"] != "relative_humidity" || second["unit"] != "%" || second["quality"] != "suspect" {
		t.Fatalf("unexpected second reading: %+v", second)
	}

	st := fwd.Status()
	if !st.Enabled || st.SentBatches != 1 || st.Ignored != 2 || st.SkippedUnsupported != 1 || st.FailedBatches != 0 {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestSentinelForwarder_RetryTransientAndNoRetryOn401(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"accepted":1,"duplicates":0,"ignored":0,"conflicts":0,"rejected":0,"unknownSensors":0}`))
	}))
	defer srv.Close()

	fwd, err := NewSentinelForwarder(SentinelConfig{
		Enabled:           true,
		BaseURL:           srv.URL,
		APIKey:            "secret-test-key-at-least-16-chars",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("NewSentinelForwarder: %v", err)
	}

	sensor := domain.Sensor{ID: uuid.New(), ExternalDeviceID: "s1", Availability: "online", SentinelForwardEnabled: true}
	_ = fwd.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricTemperature,
		CorrectedValue: 20.0,
		QualityStatus:  domain.QualityOK,
		ObservedAtUTC:  time.Now().UTC(),
	}, sensor, domain.Space{})

	fwd.FlushOnce(context.Background())

	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts (1 transient 503 + 1 success), got %d", attempts.Load())
	}
	if st := fwd.Status(); st.Accepted != 1 || st.FailedBatches != 0 {
		t.Fatalf("unexpected status after retry: %+v", st)
	}

	// Permanent 401 should NOT retry.
	var unauthAttempts atomic.Int32
	srv401 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		unauthAttempts.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv401.Close()

	fwd401, err := NewSentinelForwarder(SentinelConfig{
		Enabled:           true,
		BaseURL:           srv401.URL,
		APIKey:            "wrong-secret-key-16-chars",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("NewSentinelForwarder 401: %v", err)
	}
	_ = fwd401.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricTemperature,
		CorrectedValue: 20.0,
		QualityStatus:  domain.QualityOK,
		ObservedAtUTC:  time.Now().UTC(),
	}, sensor, domain.Space{})
	fwd401.FlushOnce(context.Background())

	if unauthAttempts.Load() != 1 {
		t.Fatalf("expected exactly 1 attempt on 401 (no retry), got %d", unauthAttempts.Load())
	}
	if st := fwd401.Status(); st.FailedBatches != 1 || st.LastError == "" {
		t.Fatalf("expected failed batch recorded on 401: %+v", st)
	}
}

func TestSentinelForwarder_ConfigValidation(t *testing.T) {
	if _, err := NewSentinelForwarder(SentinelConfig{
		Enabled: true,
		BaseURL: "http://sentinel.example.local",
		APIKey:  "secret-test-key-at-least-16-chars",
	}); err == nil {
		t.Fatal("expected error for insecure HTTP without AllowInsecureHTTP")
	}

	if _, err := NewSentinelForwarder(SentinelConfig{
		Enabled: true,
		BaseURL: "https://sentinel.example.local",
		APIKey:  "short",
	}); err == nil {
		t.Fatal("expected error for API key shorter than 16 chars")
	}

	if _, err := NewSentinelForwarder(SentinelConfig{
		Enabled:      true,
		BaseURL:      "https://sentinel.example.local",
		APIKey:       "secret-test-key-at-least-16-chars",
		SourceSystem: "INVALID UPPERCASE!",
	}); err == nil {
		t.Fatal("expected error for invalid sourceSystem pattern")
	}

	if _, err := NewSentinelForwarder(SentinelConfig{
		Enabled:           true,
		BaseURL:           "http://sentinel.example.local",
		APIKey:            "",
		AllowInsecureHTTP: true,
	}); err == nil {
		t.Fatal("expected error for empty API key even when AllowInsecureHTTP is true")
	}

	if _, err := NewSentinelForwarder(SentinelConfig{
		Enabled: true,
		BaseURL: "https://sentinel.example.local?foo=bar",
		APIKey:  "secret-test-key-at-least-16-chars",
	}); err == nil {
		t.Fatal("expected error for URL containing query parameters")
	}
}

func TestSentinelForwarder_BlocksRedirectsAndRejectsNonJSON2xx(t *testing.T) {
	var redirectTargetHit atomic.Int32
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirectTargetHit.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL+"/steal", http.StatusFound)
	}))
	defer redirectSrv.Close()

	fwd, err := NewSentinelForwarder(SentinelConfig{
		Enabled:           true,
		BaseURL:           redirectSrv.URL,
		APIKey:            "secret-test-key-at-least-16-chars",
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("NewSentinelForwarder: %v", err)
	}
	sensor := domain.Sensor{ID: uuid.New(), ExternalDeviceID: "s1", Availability: "online", SentinelForwardEnabled: true}
	_ = fwd.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricCO2,
		CorrectedValue: 650,
		Unit:           "ppm",
		QualityStatus:  domain.QualityOK,
		ObservedAtUTC:  time.Now().UTC(),
	}, sensor, domain.Space{})
	fwd.FlushOnce(context.Background())

	if redirectTargetHit.Load() != 0 {
		t.Fatalf("redirect target must never be contacted (X-Api-Key leak protection)")
	}
	if st := fwd.Status(); st.FailedBatches != 1 || st.SentBatches != 0 {
		t.Fatalf("expected redirect to fail batch cleanly: %+v", st)
	}

	// Misconfigured reverse proxy returning HTML 200 OK must not count as success.
	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body>Login</body></html>"))
	}))
	defer htmlSrv.Close()

	fwdHTML, _ := NewSentinelForwarder(SentinelConfig{
		Enabled:           true,
		BaseURL:           htmlSrv.URL,
		APIKey:            "secret-test-key-at-least-16-chars",
		AllowInsecureHTTP: true,
	})
	_ = fwdHTML.ForwardObservation(context.Background(), domain.Observation{
		ID:             uuid.New(),
		MetricType:     domain.MetricTemperature,
		CorrectedValue: 21.0,
		Unit:           "°C",
		QualityStatus:  domain.QualityOK,
		ObservedAtUTC:  time.Now().UTC(),
	}, sensor, domain.Space{})
	fwdHTML.FlushOnce(context.Background())

	if st := fwdHTML.Status(); st.FailedBatches != 1 || st.SentBatches != 0 {
		t.Fatalf("expected non-JSON 200 HTML response to fail batch: %+v", st)
	}
}

func TestSentinelForwarder_GracefulShutdownDrainAndQueueBounds(t *testing.T) {
	var receivedCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var env sentinelEnvelope
		if err := json.NewDecoder(r.Body).Decode(&env); err == nil {
			receivedCount.Add(int32(len(env.Readings)))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accepted":2,"duplicates":0,"ignored":0,"conflicts":0,"rejected":0,"unknownSensors":0}`))
	}))
	defer srv.Close()

	fwd, err := NewSentinelForwarder(SentinelConfig{
		Enabled:           true,
		BaseURL:           srv.URL,
		APIKey:            "secret-test-key-at-least-16-chars",
		AllowInsecureHTTP: true,
		FlushInterval:     time.Hour,
		MaxBatchSize:      10,
		MaxQueueSize:      2,
	})
	if err != nil {
		t.Fatalf("NewSentinelForwarder: %v", err)
	}

	sensor := domain.Sensor{ID: uuid.New(), ExternalDeviceID: "s1", Availability: "online", SentinelForwardEnabled: true}
	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		_ = fwd.ForwardObservation(context.Background(), domain.Observation{
			ID:             uuid.New(),
			MetricType:     domain.MetricTemperature,
			CorrectedValue: 20.0 + float64(i),
			Unit:           "°C",
			QualityStatus:  domain.QualityOK,
			ObservedAtUTC:  now.Add(time.Duration(i) * time.Minute),
		}, sensor, domain.Space{})
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		fwd.Run(ctx)
		close(done)
	}()
	cancel()
	<-done

	if receivedCount.Load() != 2 {
		t.Fatalf("expected 2 bounded readings drained on shutdown, got %d", receivedCount.Load())
	}
	if st := fwd.Status(); st.DroppedReadings != 1 || st.QueuedReadings != 0 {
		t.Fatalf("expected 1 dropped reading and empty queue after drain: %+v", st)
	}
}
