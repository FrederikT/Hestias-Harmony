package ingest

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/outbound"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

const (
	MaxBatchSize    = 500
	maxFieldLen     = 128
)

// EventPublisher notifies live subscribers (e.g. SSE hub) once per accepted batch.
type EventPublisher interface {
	PublishBatchUpdate(acceptedCount int, updatedAtUTC time.Time)
}

type BatchItem struct {
	ExternalReadingID *string    `json:"externalReadingId,omitempty"`
	ExternalDeviceID  string     `json:"externalDeviceId"`
	SpaceID           *uuid.UUID `json:"-"` // Internal-only (synthetic seed); never bound from external HTTP ingest.
	ObservedAtUTC     time.Time  `json:"observedAtUtc"`
	MetricType        string     `json:"metricType"`
	RawValue          float64    `json:"rawValue"`
	Unit              string     `json:"unit"`
	BatteryPercent    *float64   `json:"batteryPercent,omitempty"`
	Availability      string     `json:"availability,omitempty"`
}

type BatchRequest struct {
	SourceSystem string      `json:"sourceSystem"`
	Observations []BatchItem `json:"observations"`
}

type BatchResult struct {
	Accepted   int `json:"accepted"`
	Duplicates int `json:"duplicates"`
	Rejected   int `json:"rejected"`
}

type Service struct {
	repo      storage.Repository
	publisher EventPublisher
	forwarder outbound.ClimateForwarder
}

func NewService(repo storage.Repository, publisher EventPublisher, forwarder outbound.ClimateForwarder) *Service {
	if forwarder == nil {
		forwarder = outbound.NoopForwarder{}
	}
	return &Service{
		repo:      repo,
		publisher: publisher,
		forwarder: forwarder,
	}
}

// IngestBatch validates, calibrates, quality-checks, and idempotently persists a batch
// of readings while preserving original observation timestamps (NFR-007, FR-009, FR-010).
// Validation failures reject individual items; storage/infrastructure errors are returned
// so edge collectors retain spooled batches and retry safely.
func (s *Service) IngestBatch(ctx context.Context, collectorID *uuid.UUID, req BatchRequest) (BatchResult, error) {
	var res BatchResult
	source := strings.TrimSpace(req.SourceSystem)
	if source == "" {
		source = "unknown"
	}
	if len(source) > maxFieldLen {
		return BatchResult{}, fmt.Errorf("sourceSystem exceeds %d characters", maxFieldLen)
	}

	now := time.Now().UTC()
	for _, item := range req.Observations {
		unit, avail, extReadID, ok := validateAndNormalizeItem(item, now)
		if !ok {
			res.Rejected++
			continue
		}

		obsTime := item.ObservedAtUTC.UTC()
		sensor, err := s.repo.UpsertSensor(ctx, domain.Sensor{
			ID:               uuid.New(),
			SpaceID:          item.SpaceID,
			SourceSystem:     source,
			ExternalDeviceID: strings.TrimSpace(item.ExternalDeviceID),
			DisplayName:      strings.TrimSpace(item.ExternalDeviceID),
			BatteryPercent:   item.BatteryPercent,
			Availability:     avail,
			LastSeenAtUTC:    &obsTime,
			CreatedAtUTC:     now,
		})
		if err != nil {
			return res, fmt.Errorf("upsert sensor: %w", err)
		}

		metric := domain.MetricType(strings.TrimSpace(item.MetricType))
		cal, err := s.repo.GetActiveCalibration(ctx, sensor.ID, metric, obsTime)
		if err != nil {
			return res, fmt.Errorf("get active calibration: %w", err)
		}
		corrected := item.RawValue
		var calID *uuid.UUID
		if cal != nil {
			corrected = item.RawValue + cal.OffsetValue
			calID = &cal.ID
		}

		quality := evaluatePlausibility(metric, corrected)
		obs := domain.Observation{
			ID:                uuid.New(),
			SensorID:          sensor.ID,
			SpaceID:           sensor.SpaceID,
			CollectorID:       collectorID,
			ExternalReadingID: extReadID,
			MetricType:        metric,
			RawValue:          item.RawValue,
			CorrectedValue:    corrected,
			Unit:              unit,
			CalibrationID:     calID,
			QualityStatus:     quality,
			EvidenceType:      domain.EvidenceMeasured,
			ObservedAtUTC:     obsTime,
			IngestedAtUTC:     now,
		}

		inserted, err := s.repo.InsertObservationIdempotent(ctx, obs)
		if err != nil {
			return res, fmt.Errorf("insert observation: %w", err)
		}
		if !inserted {
			res.Duplicates++
			continue
		}
		res.Accepted++

		if s.forwarder.Enabled() && sensor.SentinelForwardEnabled {
			var sp domain.Space
			if obs.SpaceID != nil {
				if loaded, err := s.repo.GetSpace(ctx, *obs.SpaceID); err == nil {
					sp = loaded
				}
			}
			_ = s.forwarder.ForwardObservation(ctx, obs, sensor, sp)
		}
	}

	if res.Accepted > 0 && s.publisher != nil {
		s.publisher.PublishBatchUpdate(res.Accepted, now)
	}

	return res, nil
}

func validateAndNormalizeItem(item BatchItem, now time.Time) (unit string, avail string, extReadingID *string, ok bool) {
	devID := strings.TrimSpace(item.ExternalDeviceID)
	metric := strings.TrimSpace(item.MetricType)
	unit = strings.TrimSpace(item.Unit)

	if devID == "" || metric == "" || unit == "" {
		return "", "", nil, false
	}
	if len(devID) > maxFieldLen || len(metric) > maxFieldLen || len(unit) > 32 {
		return "", "", nil, false
	}
	if item.ObservedAtUTC.IsZero() || item.ObservedAtUTC.After(now.Add(15*time.Minute)) {
		return "", "", nil, false
	}
	if math.IsNaN(item.RawValue) || math.IsInf(item.RawValue, 0) {
		return "", "", nil, false
	}

	// Enforce consistent °C unit for temperature so mixed units never corrupt averages or rules.
	if metric == string(domain.MetricTemperature) {
		switch unit {
		case "°C", "C", "degC":
			unit = "°C"
		default:
			return "", "", nil, false
		}
	}

	avail = strings.TrimSpace(item.Availability)
	if avail == "" {
		avail = "online"
	}
	if avail != "online" && avail != "offline" && avail != "unknown" {
		return "", "", nil, false
	}

	if item.ExternalReadingID != nil {
		trimmed := strings.TrimSpace(*item.ExternalReadingID)
		if len(trimmed) > maxFieldLen {
			return "", "", nil, false
		}
		if trimmed != "" {
			extReadingID = &trimmed
		}
	}

	return unit, avail, extReadingID, true
}

func evaluatePlausibility(metric domain.MetricType, value float64) domain.QualityStatus {
	switch metric {
	case domain.MetricTemperature:
		if value < -50.0 || value > 70.0 {
			return domain.QualityOutOfRange
		}
	case domain.MetricRelativeHumidity:
		if value < 0.0 || value > 100.0 {
			return domain.QualityOutOfRange
		}
	case domain.MetricCO2:
		if value < 250.0 || value > 10000.0 {
			return domain.QualityOutOfRange
		}
	}
	return domain.QualityOK
}
