package storage_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

func TestPostgresRepository_MigrationsPartitioningAndIdempotency(t *testing.T) {
	dsn := os.Getenv("HESTIA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("HESTIA_TEST_DATABASE_URL not set; skipping PostgreSQL 18 integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	repo, err := storage.NewPostgresRepository(ctx, dsn)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer repo.Close()

	// Migrate must be idempotent across repeated invocations.
	if err := repo.Migrate(ctx); err != nil {
		t.Fatalf("first Migrate failed: %v", err)
	}
	if err := repo.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	spaceID := uuid.New()
	if err := repo.CreateSpace(ctx, domain.Space{
		ID:           spaceID,
		Name:         "Integration Study " + spaceID.String()[:6],
		ZoneType:     domain.ZoneIndoor,
		CreatedAtUTC: now,
		UpdatedAtUTC: now,
	}); err != nil {
		t.Fatalf("CreateSpace: %v", err)
	}

	t1 := now.Add(-10 * time.Minute)
	t0 := now.Add(-20 * time.Minute)
	batHigh := 95.0
	batLow := 40.0

	sensor, err := repo.UpsertSensor(ctx, domain.Sensor{
		ID:               uuid.New(),
		SpaceID:          &spaceID,
		SourceSystem:     "pg-test",
		ExternalDeviceID: "dev-" + spaceID.String()[:6],
		DisplayName:      "Custom Friendly Name",
		BatteryPercent:   &batHigh,
		Availability:     "online",
		LastSeenAtUTC:    &t1,
		CreatedAtUTC:     now,
	})
	if err != nil {
		t.Fatalf("UpsertSensor initial: %v", err)
	}

	// Out-of-order replay with older timestamp must NOT overwrite DisplayName or LastSeenAtUTC/Battery.
	replayed, err := repo.UpsertSensor(ctx, domain.Sensor{
		SourceSystem:     sensor.SourceSystem,
		ExternalDeviceID: sensor.ExternalDeviceID,
		DisplayName:      "Should Not Overwrite",
		BatteryPercent:   &batLow,
		Availability:     "offline",
		LastSeenAtUTC:    &t0,
		CreatedAtUTC:     now,
	})
	if err != nil {
		t.Fatalf("UpsertSensor replay: %v", err)
	}
	if replayed.DisplayName != "Custom Friendly Name" {
		t.Fatalf("expected displayName preserved, got %q", replayed.DisplayName)
	}
	if replayed.BatteryPercent == nil || *replayed.BatteryPercent != 95.0 {
		t.Fatalf("expected newer battery preserved on out-of-order replay, got %v", replayed.BatteryPercent)
	}

	// Insert historical row far in the past (lands in observations_default), then provision its partition!
	oldMonth := now.AddDate(-2, 0, 0).Truncate(time.Second)
	obsOld := domain.Observation{
		ID:             uuid.New(),
		SensorID:       sensor.ID,
		SpaceID:        &spaceID,
		MetricType:     domain.MetricTemperature,
		RawValue:       19.2,
		CorrectedValue: 19.2,
		Unit:           "°C",
		QualityStatus:  domain.QualityOK,
		EvidenceType:   domain.EvidenceMeasured,
		ObservedAtUTC:  oldMonth,
		IngestedAtUTC:  now,
	}
	inserted, err := repo.InsertObservationIdempotent(ctx, obsOld)
	if err != nil || !inserted {
		t.Fatalf("insert into default partition failed: inserted=%v err=%v", inserted, err)
	}
	// Duplicate insert must return inserted=false, err=nil.
	insertedDup, err := repo.InsertObservationIdempotent(ctx, obsOld)
	if err != nil || insertedDup {
		t.Fatalf("expected duplicate suppressed, got inserted=%v err=%v", insertedDup, err)
	}

	// Now call EnsurePartitions for that old month -> must safely migrate row out of observations_default!
	if err := repo.EnsurePartitions(ctx, oldMonth); err != nil {
		t.Fatalf("EnsurePartitions with pre-existing observations_default row failed: %v", err)
	}

	latestMap, err := repo.GetAllLatestObservations(ctx)
	if err != nil {
		t.Fatalf("GetAllLatestObservations: %v", err)
	}
	if len(latestMap[spaceID]) != 1 || latestMap[spaceID][0].RawValue != 19.2 {
		t.Fatalf("expected observation preserved after partition migration, got %+v", latestMap[spaceID])
	}
}
