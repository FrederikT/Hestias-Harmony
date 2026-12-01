package reports_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/reports"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

func TestUC07_AutomatedMonthlyReportExcludesOutdoorAndMarksMissingMetrics(t *testing.T) {
	ctx := context.Background()
	repo := storage.NewMemoryRepository()
	svc := reports.NewService(repo, 90*time.Minute)

	indoorID := uuid.New()
	outdoorID := uuid.New()
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)

	_ = repo.CreateSpace(ctx, domain.Space{ID: indoorID, Name: "Living Area", ZoneType: domain.ZoneIndoor, CreatedAtUTC: now, UpdatedAtUTC: now})
	_ = repo.CreateSpace(ctx, domain.Space{ID: outdoorID, Name: "Garden North", ZoneType: domain.ZoneOutdoor, CreatedAtUTC: now, UpdatedAtUTC: now})

	inSensor, _ := repo.UpsertSensor(ctx, domain.Sensor{ID: uuid.New(), SpaceID: &indoorID, SourceSystem: "synth", ExternalDeviceID: "in-1", DisplayName: "in-1", Availability: "online", CreatedAtUTC: now})
	outSensor, _ := repo.UpsertSensor(ctx, domain.Sensor{ID: uuid.New(), SpaceID: &outdoorID, SourceSystem: "synth", ExternalDeviceID: "out-1", DisplayName: "out-1", Availability: "online", CreatedAtUTC: now})

	// Seed November 2026 temperature-only readings (indoor ~21.0°C, outdoor ~4.0°C).
	novStart := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for h := 0; h < 24; h++ {
		ts := novStart.Add(time.Duration(h) * time.Hour)
		_, _ = repo.InsertObservationIdempotent(ctx, domain.Observation{
			ID: uuid.New(), SensorID: inSensor.ID, SpaceID: &indoorID,
			MetricType: domain.MetricTemperature, RawValue: 21.0, CorrectedValue: 21.0,
			Unit: "°C", QualityStatus: domain.QualityOK, EvidenceType: domain.EvidenceMeasured,
			ObservedAtUTC: ts, IngestedAtUTC: now,
		})
		_, _ = repo.InsertObservationIdempotent(ctx, domain.Observation{
			ID: uuid.New(), SensorID: outSensor.ID, SpaceID: &outdoorID,
			MetricType: domain.MetricTemperature, RawValue: 4.0, CorrectedValue: 4.0,
			Unit: "°C", QualityStatus: domain.QualityOK, EvidenceType: domain.EvidenceMeasured,
			ObservedAtUTC: ts, IngestedAtUTC: now,
		})
	}

	// Trigger automatic previous-month report on Dec 1 -> must generate 2026-11 + notification!
	if err := svc.EnsurePreviousMonthReport(ctx, now, time.UTC); err != nil {
		t.Fatalf("EnsurePreviousMonthReport: %v", err)
	}

	rep, err := repo.GetMonthlyReport(ctx, 2026, 11)
	if err != nil {
		t.Fatalf("expected 2026-11 report, got err=%v", err)
	}
	if rep.Payload.IndoorAverageTempC == nil || *rep.Payload.IndoorAverageTempC != 21.0 {
		t.Fatalf("expected indoor avg 21.0 (excluding 4.0°C outdoor), got %v", rep.Payload.IndoorAverageTempC)
	}
	if len(rep.Payload.Spaces) != 2 {
		t.Fatalf("expected 2 spaces in report, got %d", len(rep.Payload.Spaces))
	}
	// Verify missing humidity & CO2 are explicitly listed (never fabricated!).
	if len(rep.Payload.Spaces[0].MissingMetrics) != 2 {
		t.Fatalf("expected 2 missing metrics (RH, CO2) in temperature-only mode, got %+v", rep.Payload.Spaces[0].MissingMetrics)
	}

	notifs, _ := repo.ListNotifications(ctx, 10)
	if len(notifs) != 1 || notifs[0].Category != "report_ready" {
		t.Fatalf("expected 1 report_ready notification, got %+v", notifs)
	}
}

func TestEnsurePreviousMonthReport_MonthEndNoOverflow(t *testing.T) {
	ctx := context.Background()
	repo := storage.NewMemoryRepository()
	svc := reports.NewService(repo, 90*time.Minute)

	// March 31 must generate February (2026-02), NEVER March (2026-03)!
	mar31 := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	if err := svc.EnsurePreviousMonthReport(ctx, mar31, time.UTC); err != nil {
		t.Fatalf("EnsurePreviousMonthReport on Mar 31: %v", err)
	}
	if _, err := repo.GetMonthlyReport(ctx, 2026, 2); err != nil {
		t.Fatalf("expected 2026-02 report on Mar 31, got err=%v", err)
	}
	if _, err := repo.GetMonthlyReport(ctx, 2026, 3); err == nil {
		t.Fatal("Mar 31 must NOT generate incomplete 2026-03 report")
	}
}
