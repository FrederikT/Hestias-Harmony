package ingest_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	"github.com/hestias-harmony/hestias-harmony/internal/outbound"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

type spyPublisher struct {
	calls    int
	accepted int
}

func (s *spyPublisher) PublishBatchUpdate(acceptedCount int, _ time.Time) {
	s.calls++
	s.accepted += acceptedCount
}

type failingRepo struct {
	*storage.MemoryRepository
	failInsert error
}

func (f *failingRepo) InsertObservationIdempotent(_ context.Context, _ domain.Observation) (bool, error) {
	return false, f.failInsert
}

func TestIngestBatch_CalibrationProvenanceAndPlausibility(t *testing.T) {
	ctx := context.Background()
	repo := storage.NewMemoryRepository()
	pub := &spyPublisher{}
	svc := ingest.NewService(repo, pub, outbound.NoopForwarder{})

	spaceID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	_ = repo.CreateSpace(ctx, domain.Space{ID: spaceID, Name: "Study", ZoneType: domain.ZoneIndoor, CreatedAtUTC: now, UpdatedAtUTC: now})

	sensor, err := repo.UpsertSensor(ctx, domain.Sensor{
		ID:               uuid.New(),
		SpaceID:          &spaceID,
		SourceSystem:     "zigbee2mqtt",
		ExternalDeviceID: "zb-1",
		DisplayName:      "Study Sensor",
		Availability:     "online",
		CreatedAtUTC:     now,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Add two calibrations: one active (+0.5°C) and one in the future (+5.0°C, must NOT apply yet).
	calActive := domain.SensorCalibration{
		ID:           uuid.New(),
		SensorID:     sensor.ID,
		MetricType:   domain.MetricTemperature,
		OffsetValue:  0.5,
		Reason:       "reference thermometer comparison",
		ValidFromUTC: now.Add(-2 * time.Hour),
	}
	calFuture := domain.SensorCalibration{
		ID:           uuid.New(),
		SensorID:     sensor.ID,
		MetricType:   domain.MetricTemperature,
		OffsetValue:  5.0,
		Reason:       "future test",
		ValidFromUTC: now.Add(2 * time.Hour),
	}
	repo.AddCalibration(calActive)
	repo.AddCalibration(calFuture)

	obsTime := now.Add(-5 * time.Minute)
	emptyID := "   "
	res, err := svc.IngestBatch(ctx, nil, ingest.BatchRequest{
		SourceSystem: "zigbee2mqtt",
		Observations: []ingest.BatchItem{
			{
				ExternalReadingID: &emptyID, // Must coerce to nil
				ExternalDeviceID:  "zb-1",
				ObservedAtUTC:     obsTime,
				MetricType:        "temperature",
				RawValue:          21.0,
				Unit:              "C", // Normalized to °C
			},
			{
				ExternalDeviceID: "zb-1",
				ObservedAtUTC:    obsTime.Add(1 * time.Minute),
				MetricType:       "temperature",
				RawValue:         95.0, // Out of range (> 70°C)
				Unit:             "°C",
			},
			{
				ExternalDeviceID: "zb-1",
				ObservedAtUTC:    obsTime.Add(2 * time.Minute),
				MetricType:       "temperature",
				RawValue:         70.0,
				Unit:             "°F", // Rejected incompatible unit
			},
			{
				ExternalDeviceID: "zb-1",
				ObservedAtUTC:    now.Add(2 * time.Hour), // Rejected future timestamp
				MetricType:       "temperature",
				RawValue:         20.0,
				Unit:             "°C",
			},
			{
				ExternalDeviceID: "zb-1",
				ObservedAtUTC:    obsTime.Add(3 * time.Minute),
				MetricType:       "temperature",
				RawValue:         math.NaN(), // Rejected NaN
				Unit:             "°C",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Accepted != 2 || res.Rejected != 3 || res.Duplicates != 0 {
		t.Fatalf("unexpected batch result: %+v", res)
	}
	if pub.calls != 1 || pub.accepted != 2 {
		t.Fatalf("expected single batch SSE notification for 2 readings, got calls=%d accepted=%d", pub.calls, pub.accepted)
	}

	hist, err := repo.GetHistory(ctx, spaceID, domain.MetricTemperature, now.Add(-1*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 {
		t.Fatalf("expected 2 stored observations, got %d", len(hist))
	}

	// Verify calibration provenance on first observation.
	first := hist[0]
	if first.RawValue != 21.0 || first.CorrectedValue != 21.5 || first.Unit != "°C" {
		t.Fatalf("unexpected calibration provenance: raw=%v corrected=%v unit=%s", first.RawValue, first.CorrectedValue, first.Unit)
	}
	if first.CalibrationID == nil || *first.CalibrationID != calActive.ID {
		t.Fatalf("expected active calibration ID %v, got %v", calActive.ID, first.CalibrationID)
	}
	if first.ExternalReadingID != nil {
		t.Fatalf("expected whitespace externalReadingId to coerce to nil, got %v", *first.ExternalReadingID)
	}
	if first.QualityStatus != domain.QualityOK {
		t.Fatalf("expected QualityOK, got %s", first.QualityStatus)
	}

	// Verify plausibility flagging on second observation.
	if hist[1].QualityStatus != domain.QualityOutOfRange {
		t.Fatalf("expected QualityOutOfRange for 95.5°C, got %s", hist[1].QualityStatus)
	}
}

func TestIngestBatch_PropagatesStorageErrors(t *testing.T) {
	ctx := context.Background()
	repo := &failingRepo{
		MemoryRepository: storage.NewMemoryRepository(),
		failInsert:       errors.New("db connection dropped"),
	}
	svc := ingest.NewService(repo, nil, outbound.NoopForwarder{})

	_, err := svc.IngestBatch(ctx, nil, ingest.BatchRequest{
		SourceSystem: "zigbee2mqtt",
		Observations: []ingest.BatchItem{
			{
				ExternalDeviceID: "zb-1",
				ObservedAtUTC:    time.Now().UTC().Add(-1 * time.Minute),
				MetricType:       "temperature",
				RawValue:         21.0,
				Unit:             "°C",
			},
		},
	})
	if err == nil {
		t.Fatal("expected storage error to be propagated instead of swallowed")
	}
}
