package outbound

import (
	"context"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

// ForwarderStatus reports non-secret operational telemetry for an outbound adapter.
// API keys and credentials are never included.
type ForwarderStatus struct {
	Enabled            bool       `json:"enabled"`
	Adapter            string     `json:"adapter"`
	EndpointConfigured bool       `json:"endpointConfigured"`
	SourceSystem       string     `json:"sourceSystem,omitempty"`
	QueuedReadings     int        `json:"queuedReadings"`
	SentBatches        int64      `json:"sentBatches"`
	FailedBatches      int64      `json:"failedBatches"`
	DroppedReadings    int64      `json:"droppedReadings"`
	SkippedUnsupported int64      `json:"skippedUnsupported"`
	Accepted           int64      `json:"accepted"`
	Duplicates         int64      `json:"duplicates"`
	Ignored            int64      `json:"ignored"`
	Conflicts          int64      `json:"conflicts"`
	Rejected           int64      `json:"rejected"`
	UnknownSensors     int64      `json:"unknownSensors"`
	LastSuccessAtUTC   *time.Time `json:"lastSuccessAtUtc,omitempty"`
	LastError          string     `json:"lastError,omitempty"`
}

// ClimateForwarder is the optional, disabled-by-default outbound adapter port
// for external integrations such as Persephone's Sentinel (ADR 0004, M6).
// Implementations MUST be non-blocking and MUST NEVER fail Hestia Core's own ingestion.
type ClimateForwarder interface {
	Enabled() bool
	ForwardObservation(ctx context.Context, obs domain.Observation, sensor domain.Sensor, space domain.Space) error
	Status() ForwarderStatus
}

// NoopForwarder is the default implementation when outbound forwarding is disabled.
type NoopForwarder struct{}

func (NoopForwarder) Enabled() bool { return false }

func (NoopForwarder) ForwardObservation(_ context.Context, _ domain.Observation, _ domain.Sensor, _ domain.Space) error {
	return nil
}

func (NoopForwarder) Status() ForwarderStatus {
	return ForwarderStatus{
		Enabled: false,
		Adapter: "none",
	}
}
