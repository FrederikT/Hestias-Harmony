package outbound

import (
	"context"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

// ClimateForwarder is the provisional, disabled-by-default outbound adapter port
// reserved for optional future integrations such as Persephone's Sentinel (ADR 0004).
// Concrete implementations must only be added after verifying the finalized target
// contract (ADR 0006, OpenAPI, JSON Schema) in Milestone 6.
type ClimateForwarder interface {
	Enabled() bool
	ForwardObservation(ctx context.Context, obs domain.Observation, space domain.Space) error
}

// NoopForwarder is the default implementation when outbound forwarding is disabled.
type NoopForwarder struct{}

func (NoopForwarder) Enabled() bool { return false }

func (NoopForwarder) ForwardObservation(_ context.Context, _ domain.Observation, _ domain.Space) error {
	return nil
}
