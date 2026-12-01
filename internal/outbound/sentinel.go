package outbound

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

const (
	sentinelSchemaVersion   = "1.0"
	sentinelIngestPath      = "/api/v1/sensors/readings"
	sentinelMaxBatchItems   = 500
	sentinelMaxPayloadBytes = 256 * 1024
	sentinelMaxResponseRead = 256 * 1024
	sentinelMaxDeviceIDLen  = 128
	sentinelMaxReadingIDLen = 128
	defaultFlushInterval    = 5 * time.Second
	defaultMaxBatchSize     = 100
	defaultMaxQueueSize     = 2000
	defaultHTTPTimeout      = 10 * time.Second
	maxSendAttempts         = 3
)

var sentinelSourceSystemPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// SentinelConfig configures the optional Persephone's Sentinel HTTP/JSON v1.0 forwarder.
type SentinelConfig struct {
	Enabled           bool
	BaseURL           string
	APIKey            string
	SourceSystem      string
	AllowInsecureHTTP bool
	FlushInterval     time.Duration
	MaxBatchSize      int
	MaxQueueSize      int
	Timeout           time.Duration
	HTTPClient        *http.Client
	Logger            *slog.Logger
}

// sentinelEnvelope matches Persephone's Sentinel sensor-ingest-v1.schema.json (additionalProperties: false).
type sentinelEnvelope struct {
	SchemaVersion string            `json:"schemaVersion"`
	SourceSystem  string            `json:"sourceSystem"`
	Readings      []sentinelReading `json:"readings"`
}

// sentinelReading matches $defs.sensorReading in sensor-ingest-v1.schema.json (additionalProperties: false).
type sentinelReading struct {
	ExternalDeviceID  string  `json:"externalDeviceId"`
	ObservedAtUTC     string  `json:"observedAtUtc"`
	Metric            string  `json:"metric"`
	Value             float64 `json:"value"`
	Unit              string  `json:"unit"`
	ValueKind         string  `json:"valueKind"`
	Quality           string  `json:"quality,omitempty"`
	Availability      string  `json:"availability,omitempty"`
	ExternalReadingID string  `json:"externalReadingId,omitempty"`
}

type sentinelIngestResponse struct {
	Accepted       int `json:"accepted"`
	Duplicates     int `json:"duplicates"`
	Ignored        int `json:"ignored"`
	Conflicts      int `json:"conflicts"`
	Rejected       int `json:"rejected"`
	UnknownSensors int `json:"unknownSensors"`
}

// SentinelForwarder asynchronously batches and forwards opted-in sensor observations
// to Persephone's Sentinel via POST /api/v1/sensors/readings (Contract v1.0 / ADR 0006).
type SentinelForwarder struct {
	endpointURL   string
	apiKey        string
	sourceSystem  string
	flushInterval time.Duration
	maxBatchSize  int
	maxQueueSize  int
	client        *http.Client
	logger        *slog.Logger

	mu      sync.Mutex
	queue   []sentinelReading
	flushCh chan struct{}

	sentBatches        int64
	failedBatches      int64
	droppedReadings    int64
	skippedUnsupported int64
	accepted           int64
	duplicates         int64
	ignored            int64
	conflicts          int64
	rejected           int64
	unknownSensors     int64
	lastSuccessAtUTC   *time.Time
	lastError          string
}

// ValidateSentinelSourceSystem verifies compatibility with Sentinel's schema pattern.
func ValidateSentinelSourceSystem(s string) bool {
	return sentinelSourceSystemPattern.MatchString(s)
}

func refuseRedirects(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

// NewSentinelForwarder validates configuration and constructs an async Sentinel forwarder.
func NewSentinelForwarder(cfg SentinelConfig) (*SentinelForwarder, error) {
	if !cfg.Enabled {
		return nil, errors.New("sentinel forwarder is not enabled")
	}
	rawURL := strings.TrimSpace(cfg.BaseURL)
	if rawURL == "" {
		return nil, errors.New("HESTIA_SENTINEL_URL is required when HESTIA_SENTINEL_ENABLED=true")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		// Never echo rawURL in errors in case it contains embedded credentials.
		return nil, errors.New("invalid HESTIA_SENTINEL_URL format")
	}
	if parsed.User != nil {
		return nil, errors.New("HESTIA_SENTINEL_URL must not embed credentials; use HESTIA_SENTINEL_API_KEY")
	}
	if parsed.Hostname() == "" {
		return nil, errors.New("HESTIA_SENTINEL_URL must include a valid hostname")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("HESTIA_SENTINEL_URL must not contain query parameters or fragments")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(scheme == "http" && cfg.AllowInsecureHTTP) {
		return nil, errors.New("HESTIA_SENTINEL_URL must use https (or set HESTIA_SENTINEL_ALLOW_INSECURE_HTTP=true for trusted LAN/dev)")
	}

	apiKey := strings.TrimSpace(cfg.APIKey)
	if len(apiKey) < 16 {
		return nil, errors.New("HESTIA_SENTINEL_API_KEY must be at least 16 characters (per Sentinel ADR 0006)")
	}

	sourceSystem := strings.TrimSpace(cfg.SourceSystem)
	if sourceSystem == "" {
		sourceSystem = "hestias-harmony"
	}
	if !ValidateSentinelSourceSystem(sourceSystem) {
		return nil, fmt.Errorf("invalid HESTIA_SENTINEL_SOURCE_SYSTEM %q (must match ^[a-z0-9][a-z0-9._-]{0,63}$)", sourceSystem)
	}

	flushInterval := cfg.FlushInterval
	if flushInterval <= 0 {
		flushInterval = defaultFlushInterval
	}
	maxBatchSize := cfg.MaxBatchSize
	if maxBatchSize <= 0 {
		maxBatchSize = defaultMaxBatchSize
	}
	if maxBatchSize > sentinelMaxBatchItems {
		maxBatchSize = sentinelMaxBatchItems
	}
	maxQueueSize := cfg.MaxQueueSize
	if maxQueueSize <= 0 {
		maxQueueSize = defaultMaxQueueSize
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	var client *http.Client
	if cfg.HTTPClient == nil {
		client = &http.Client{
			Timeout:       timeout,
			CheckRedirect: refuseRedirects,
		}
	} else {
		copied := *cfg.HTTPClient
		if copied.CheckRedirect == nil {
			copied.CheckRedirect = refuseRedirects
		}
		if copied.Timeout <= 0 {
			copied.Timeout = timeout
		}
		client = &copied
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	endpointURL := parsed
	cleanPath := strings.TrimRight(parsed.Path, "/")
	if !strings.HasSuffix(cleanPath, sentinelIngestPath) {
		endpointURL = parsed.JoinPath(sentinelIngestPath)
	}

	return &SentinelForwarder{
		endpointURL:   endpointURL.String(),
		apiKey:        apiKey,
		sourceSystem:  sourceSystem,
		flushInterval: flushInterval,
		maxBatchSize:  maxBatchSize,
		maxQueueSize:  maxQueueSize,
		client:        client,
		logger:        logger,
		queue:         make([]sentinelReading, 0, maxBatchSize),
		flushCh:       make(chan struct{}, 1),
	}, nil
}

func (f *SentinelForwarder) Enabled() bool { return true }

// ForwardObservation maps and enqueues an opted-in sensor reading without blocking ingest.
func (f *SentinelForwarder) ForwardObservation(_ context.Context, obs domain.Observation, sensor domain.Sensor, _ domain.Space) error {
	if !sensor.SentinelForwardEnabled {
		return nil
	}

	reading, ok := mapObservationToSentinelReading(obs, sensor)
	if !ok {
		f.mu.Lock()
		f.skippedUnsupported++
		f.mu.Unlock()
		return nil
	}

	shouldTrigger := false
	f.mu.Lock()
	if len(f.queue) >= f.maxQueueSize {
		// Bounded queue: drop oldest reading and shift in place so backing memory never grows unboundedly.
		copy(f.queue, f.queue[1:])
		f.queue[len(f.queue)-1] = reading
		f.droppedReadings++
	} else {
		f.queue = append(f.queue, reading)
	}
	if len(f.queue) >= f.maxBatchSize {
		shouldTrigger = true
	}
	f.mu.Unlock()

	if shouldTrigger {
		select {
		case f.flushCh <- struct{}{}:
		default:
		}
	}
	return nil
}

// Run flushes queued batches periodically until ctx is cancelled, then attempts one final drain.
func (f *SentinelForwarder) Run(ctx context.Context) {
	ticker := time.NewTicker(f.flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			drainCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			f.FlushOnce(drainCtx)
			cancel()
			return
		case <-f.flushCh:
			f.FlushOnce(ctx)
		case <-ticker.C:
			f.FlushOnce(ctx)
		}
	}
}

// FlushOnce sends currently queued readings in contract-compliant batches (<= 500 items, <= 256 KiB).
// Stops immediately if ctx is cancelled or a downstream failure occurs so remaining queued readings
// are preserved for the next flush or graceful shutdown drain.
func (f *SentinelForwarder) FlushOnce(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		batch := f.dequeueBatch()
		if len(batch) == 0 {
			return
		}
		if !f.sendWithChunking(ctx, batch) {
			if ctx.Err() != nil {
				f.requeueFront(batch)
			}
			return
		}
	}
}

func (f *SentinelForwarder) dequeueBatch() []sentinelReading {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queue) == 0 {
		return nil
	}
	n := len(f.queue)
	if n > f.maxBatchSize {
		n = f.maxBatchSize
	}
	batch := make([]sentinelReading, n)
	copy(batch, f.queue[:n])
	remaining := len(f.queue) - n
	copy(f.queue, f.queue[n:])
	for i := remaining; i < len(f.queue); i++ {
		f.queue[i] = sentinelReading{}
	}
	f.queue = f.queue[:remaining]
	return batch
}

func (f *SentinelForwarder) requeueFront(batch []sentinelReading) {
	if len(batch) == 0 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	combined := make([]sentinelReading, 0, len(batch)+len(f.queue))
	combined = append(combined, batch...)
	combined = append(combined, f.queue...)
	if len(combined) > f.maxQueueSize {
		overflow := len(combined) - f.maxQueueSize
		combined = combined[overflow:]
		f.droppedReadings += int64(overflow)
	}
	f.queue = combined
}

func (f *SentinelForwarder) sendWithChunking(ctx context.Context, batch []sentinelReading) bool {
	if len(batch) == 0 || ctx.Err() != nil {
		return ctx.Err() == nil
	}
	payload, err := json.Marshal(sentinelEnvelope{
		SchemaVersion: sentinelSchemaVersion,
		SourceSystem:  f.sourceSystem,
		Readings:      batch,
	})
	if err != nil {
		f.recordFailure(fmt.Errorf("marshal sentinel payload: %w", err))
		return false
	}
	if len(payload) > sentinelMaxPayloadBytes {
		if len(batch) == 1 {
			f.recordFailure(errors.New("single reading exceeds 256 KiB sentinel payload limit"))
			return false
		}
		mid := len(batch) / 2
		if !f.sendWithChunking(ctx, batch[:mid]) {
			return false
		}
		return f.sendWithChunking(ctx, batch[mid:])
	}

	var lastErr error
	backoff := time.Second
	for attempt := 1; attempt <= maxSendAttempts; attempt++ {
		if ctx.Err() != nil {
			return false
		}
		respBody, retryable, err := f.postPayload(ctx, payload)
		if err == nil {
			f.recordSuccess(respBody)
			return true
		}
		lastErr = err
		if !retryable || attempt == maxSendAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(backoff):
			backoff *= 2
		}
	}
	f.recordFailure(lastErr)
	return false
}

func (f *SentinelForwarder) postPayload(ctx context.Context, payload []byte) (sentinelIngestResponse, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.endpointURL, bytes.NewReader(payload))
	if err != nil {
		return sentinelIngestResponse{}, false, errors.New("failed to build sentinel request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", f.apiKey)

	resp, err := f.client.Do(req)
	if err != nil {
		// Unwrap *url.Error so endpointURL is never exposed in status telemetry.
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil {
			return sentinelIngestResponse{}, true, fmt.Errorf("sentinel HTTP %s failed: %v", urlErr.Op, urlErr.Err)
		}
		return sentinelIngestResponse{}, true, errors.New("sentinel HTTP request failed")
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, sentinelMaxResponseRead))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		var parsed sentinelIngestResponse
		trimmed := bytes.TrimSpace(body)
		if len(trimmed) > 0 {
			if err := json.Unmarshal(trimmed, &parsed); err != nil {
				return sentinelIngestResponse{}, false, errors.New("sentinel returned non-JSON 2xx response")
			}
		}
		return parsed, false, nil
	}

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return sentinelIngestResponse{}, false, fmt.Errorf("sentinel redirect blocked (HTTP %d)", resp.StatusCode)
	}

	retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
	return sentinelIngestResponse{}, retryable, fmt.Errorf("sentinel returned HTTP %d", resp.StatusCode)
}

func (f *SentinelForwarder) recordSuccess(res sentinelIngestResponse) {
	now := time.Now().UTC()
	f.mu.Lock()
	f.sentBatches++
	f.accepted += int64(res.Accepted)
	f.duplicates += int64(res.Duplicates)
	f.ignored += int64(res.Ignored)
	f.conflicts += int64(res.Conflicts)
	f.rejected += int64(res.Rejected)
	f.unknownSensors += int64(res.UnknownSensors)
	f.lastSuccessAtUTC = &now
	f.lastError = ""
	f.mu.Unlock()
}

func (f *SentinelForwarder) recordFailure(err error) {
	msg := "unknown error"
	if err != nil {
		msg = truncateRunes(err.Error(), 256)
	}
	f.mu.Lock()
	f.failedBatches++
	f.lastError = msg
	f.mu.Unlock()
	f.logger.Warn("sentinel outbound batch failed", "err", msg)
}

// Status returns a thread-safe snapshot of operational telemetry without any secret material.
func (f *SentinelForwarder) Status() ForwarderStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	var lastSuccess *time.Time
	if f.lastSuccessAtUTC != nil {
		t := *f.lastSuccessAtUTC
		lastSuccess = &t
	}
	return ForwarderStatus{
		Enabled:            true,
		Adapter:            "persephones-sentinel-v1",
		EndpointConfigured: f.endpointURL != "",
		SourceSystem:       f.sourceSystem,
		QueuedReadings:     len(f.queue),
		SentBatches:        f.sentBatches,
		FailedBatches:      f.failedBatches,
		DroppedReadings:    f.droppedReadings,
		SkippedUnsupported: f.skippedUnsupported,
		Accepted:           f.accepted,
		Duplicates:         f.duplicates,
		Ignored:            f.ignored,
		Conflicts:          f.conflicts,
		Rejected:           f.rejected,
		UnknownSensors:     f.unknownSensors,
		LastSuccessAtUTC:   lastSuccess,
		LastError:          f.lastError,
	}
}

// mapObservationToSentinelReading translates a Hestia observation into Sentinel's v1.0 contract.
// Returns (reading, false) for metrics outside Sentinel's v1.0 enum, incompatible units, or non-finite values.
func mapObservationToSentinelReading(obs domain.Observation, sensor domain.Sensor) (sentinelReading, bool) {
	if math.IsNaN(obs.CorrectedValue) || math.IsInf(obs.CorrectedValue, 0) || obs.ObservedAtUTC.IsZero() {
		return sentinelReading{}, false
	}

	rawUnit := strings.TrimSpace(obs.Unit)
	var metric, unit string
	switch obs.MetricType {
	case domain.MetricTemperature:
		switch rawUnit {
		case "", "°C", "C", "degC":
			metric = "air_temperature"
			unit = "C"
		default:
			return sentinelReading{}, false
		}
	case domain.MetricRelativeHumidity:
		switch strings.ToLower(rawUnit) {
		case "", "%", "%rh", "rh":
			metric = "relative_humidity"
			unit = "%"
		default:
			return sentinelReading{}, false
		}
	case domain.MetricCO2:
		switch strings.ToLower(rawUnit) {
		case "", "ppm":
			metric = "co2"
			unit = "ppm"
		default:
			return sentinelReading{}, false
		}
	default:
		return sentinelReading{}, false
	}

	deviceID := strings.TrimSpace(sensor.ExternalDeviceID)
	if sensor.SentinelExternalDeviceID != nil && strings.TrimSpace(*sensor.SentinelExternalDeviceID) != "" {
		deviceID = strings.TrimSpace(*sensor.SentinelExternalDeviceID)
	}
	if deviceID == "" {
		return sentinelReading{}, false
	}
	deviceID = truncateRunes(deviceID, sentinelMaxDeviceIDLen)

	quality := "valid"
	switch obs.QualityStatus {
	case domain.QualityOK:
		quality = "valid"
	case domain.QualityOutOfRange:
		quality = "out_of_range"
	case domain.QualitySpike, domain.QualityStale, domain.QualitySensorConflict:
		quality = "suspect"
	}

	avail := strings.TrimSpace(sensor.Availability)
	if avail != "online" && avail != "offline" && avail != "unknown" {
		avail = "unknown"
	}

	extReadingID := obs.ID.String()
	if obs.ExternalReadingID != nil && strings.TrimSpace(*obs.ExternalReadingID) != "" {
		extReadingID = strings.TrimSpace(*obs.ExternalReadingID)
	}
	extReadingID = truncateRunes(extReadingID, sentinelMaxReadingIDLen)

	return sentinelReading{
		ExternalDeviceID:  deviceID,
		ObservedAtUTC:     obs.ObservedAtUTC.UTC().Format(time.RFC3339),
		Metric:            metric,
		Value:             obs.CorrectedValue,
		Unit:              unit,
		ValueKind:         "physical",
		Quality:           quality,
		Availability:      avail,
		ExternalReadingID: extReadingID,
	}, true
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}
