package synthetic

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

// SeedSpec defines a deterministic generic temperature-only demo space.
type SeedSpec struct {
	Name      string
	ZoneType  domain.ZoneType
	DeviceID  string
	BaseTempC float64
	Amplitude float64
	PhaseHour float64
}

// DefaultTemperatureOnlySpecs provides generic, non-personal spaces covering
// indoor, sheltered outdoor, and outdoor zones (UC-01, FR-002, FR-003, FR-005).
var DefaultTemperatureOnlySpecs = []SeedSpec{
	{Name: "Living Area", ZoneType: domain.ZoneIndoor, DeviceID: "synth-temp-living", BaseTempC: 21.8, Amplitude: 1.6, PhaseHour: 16.0},
	{Name: "Study", ZoneType: domain.ZoneIndoor, DeviceID: "synth-temp-study", BaseTempC: 23.2, Amplitude: 1.9, PhaseHour: 15.0},
	{Name: "Covered Patio", ZoneType: domain.ZoneShelteredOutdoor, DeviceID: "synth-temp-patio", BaseTempC: 16.5, Amplitude: 4.0, PhaseHour: 14.5},
	{Name: "Garden North", ZoneType: domain.ZoneOutdoor, DeviceID: "synth-temp-outdoor", BaseTempC: 15.2, Amplitude: 5.2, PhaseHour: 14.0},
}

// Generator produces realistic, deterministic temperature-only synthetic readings
// without requiring physical Zigbee hardware.
type Generator struct {
	repo      storage.Repository
	ingestSvc *ingest.Service
	logger    *slog.Logger
	spaceIDs  map[string]uuid.UUID
}

func NewGenerator(repo storage.Repository, ingestSvc *ingest.Service, logger *slog.Logger) *Generator {
	return &Generator{
		repo:      repo,
		ingestSvc: ingestSvc,
		logger:    logger,
		spaceIDs:  make(map[string]uuid.UUID),
	}
}

// SeedIfEmpty creates the default synthetic spaces and backfills 48 hours of
// temperature-only observations (every 15 minutes) if no spaces exist yet.
func (g *Generator) SeedIfEmpty(ctx context.Context) error {
	existing, err := g.repo.ListSpaces(ctx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		for _, sp := range existing {
			g.spaceIDs[sp.Name] = sp.ID
		}
		return nil
	}

	now := time.Now().UTC().Truncate(time.Minute)
	outdoorID := uuid.New()
	for _, spec := range DefaultTemperatureOnlySpecs {
		id := uuid.New()
		if spec.ZoneType == domain.ZoneOutdoor {
			id = outdoorID
		}
		g.spaceIDs[spec.Name] = id
	}

	// Create outdoor space first so indoor spaces can reference it.
	for _, spec := range DefaultTemperatureOnlySpecs {
		if spec.ZoneType != domain.ZoneOutdoor {
			continue
		}
		if err := g.repo.CreateSpace(ctx, domain.Space{
			ID:           g.spaceIDs[spec.Name],
			Name:         spec.Name,
			ZoneType:     spec.ZoneType,
			CreatedAtUTC: now,
			UpdatedAtUTC: now,
		}); err != nil {
			return err
		}
	}

	for _, spec := range DefaultTemperatureOnlySpecs {
		if spec.ZoneType == domain.ZoneOutdoor {
			continue
		}
		var outRef *uuid.UUID
		if spec.ZoneType == domain.ZoneIndoor {
			ref := outdoorID
			outRef = &ref
		}
		if err := g.repo.CreateSpace(ctx, domain.Space{
			ID:                      g.spaceIDs[spec.Name],
			Name:                    spec.Name,
			ZoneType:                spec.ZoneType,
			OutdoorReferenceSpaceID: outRef,
			CreatedAtUTC:            now,
			UpdatedAtUTC:            now,
		}); err != nil {
			return err
		}
	}

	// Backfill 48 hours of 15-minute temperature-only points (192 points per sensor).
	start := now.Add(-48 * time.Hour)
	var batch []ingest.BatchItem
	for ts := start; !ts.After(now); ts = ts.Add(15 * time.Minute) {
		for _, spec := range DefaultTemperatureOnlySpecs {
			spID := g.spaceIDs[spec.Name]
			extID := fmt.Sprintf("%s-%d", spec.DeviceID, ts.Unix())
			batch = append(batch, ingest.BatchItem{
				ExternalReadingID: &extID,
				ExternalDeviceID:  spec.DeviceID,
				SpaceID:           &spID,
				ObservedAtUTC:     ts,
				MetricType:        string(domain.MetricTemperature),
				RawValue:          SimulateTemperature(spec, ts),
				Unit:              "°C",
				Availability:      "online",
			})
			if len(batch) >= 200 {
				if _, err := g.ingestSvc.IngestBatch(ctx, nil, ingest.BatchRequest{
					SourceSystem: "synthetic-demo",
					Observations: batch,
				}); err != nil {
					return err
				}
				batch = batch[:0]
			}
		}
	}
	if len(batch) > 0 {
		if _, err := g.ingestSvc.IngestBatch(ctx, nil, ingest.BatchRequest{
			SourceSystem: "synthetic-demo",
			Observations: batch,
		}); err != nil {
			return err
		}
	}

	if g.logger != nil {
		g.logger.Info("seeded synthetic temperature-only demo spaces and 48h history", "spaces", len(DefaultTemperatureOnlySpecs))
	}
	return nil
}

// Run emits live synthetic temperature-only observations at the configured interval until ctx is cancelled.
func (g *Generator) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case ts := <-ticker.C:
			utc := ts.UTC().Truncate(time.Second)
			items := make([]ingest.BatchItem, 0, len(DefaultTemperatureOnlySpecs))
			for _, spec := range DefaultTemperatureOnlySpecs {
				spID, ok := g.spaceIDs[spec.Name]
				if !ok {
					continue
				}
				extID := fmt.Sprintf("%s-%d", spec.DeviceID, utc.Unix())
				items = append(items, ingest.BatchItem{
					ExternalReadingID: &extID,
					ExternalDeviceID:  spec.DeviceID,
					SpaceID:           &spID,
					ObservedAtUTC:     utc,
					MetricType:        string(domain.MetricTemperature),
					RawValue:          SimulateTemperature(spec, utc),
					Unit:              "°C",
					Availability:      "online",
				})
			}
			_, _ = g.ingestSvc.IngestBatch(ctx, nil, ingest.BatchRequest{
				SourceSystem: "synthetic-demo",
				Observations: items,
			})
		}
	}
}

// SimulateTemperature returns a deterministic diurnal temperature curve with gentle sub-hour variation.
func SimulateTemperature(spec SeedSpec, ts time.Time) float64 {
	hour := float64(ts.UTC().Hour()) + float64(ts.UTC().Minute())/60.0
	diurnal := math.Cos(2.0 * math.Pi * (hour - spec.PhaseHour) / 24.0)
	micro := 0.12 * math.Sin(2.0*math.Pi*float64(ts.Unix()%3600)/3600.0)
	val := spec.BaseTempC + spec.Amplitude*diurnal + micro
	return math.Round(val*100) / 100
}
