package domain

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestComputeTimeWeightedStats_IrregularIntervalsAndGaps(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	// Rapid cluster at 20°C (0m, 1m, 2m) followed by 58m hold at 26°C.
	// Arithmetic mean would be heavily biased toward 20°C (~21.5°C).
	// Trapezoidal time-weighted average should be much closer to 23°C.
	points := []TimeSeriesPoint{
		{ObservedAtUTC: base, Value: 20.0, RawValue: 20.0, QualityStatus: QualityOK},
		{ObservedAtUTC: base.Add(1 * time.Minute), Value: 20.0, RawValue: 20.0, QualityStatus: QualityOK},
		{ObservedAtUTC: base.Add(2 * time.Minute), Value: 20.0, RawValue: 20.0, QualityStatus: QualityOK},
		{ObservedAtUTC: base.Add(60 * time.Minute), Value: 26.0, RawValue: 26.0, QualityStatus: QualityOK},
	}

	stats := ComputeTimeWeightedStats(points, base, base.Add(60*time.Minute), 90*time.Minute)
	if stats.SampleCount != 4 {
		t.Fatalf("expected 4 samples, got %d", stats.SampleCount)
	}
	if stats.DataIncomplete {
		t.Fatalf("expected complete window, got DataIncomplete=true")
	}
	if stats.Min == nil || *stats.Min != 20.0 {
		t.Fatalf("expected min 20.0, got %v", stats.Min)
	}
	if stats.Max == nil || *stats.Max != 26.0 {
		t.Fatalf("expected max 26.0, got %v", stats.Max)
	}
	// Expected integral: (20*2 + 23*58) / 60 = 1374 / 60 = 22.90
	if stats.TimeWeightedAvg == nil || math.Abs(*stats.TimeWeightedAvg-22.90) > 0.02 {
		t.Fatalf("expected time-weighted avg ~22.90, got %v", stats.TimeWeightedAvg)
	}

	// Now test with a strict 30-minute maxGap -> should flag DataIncomplete.
	gapStats := ComputeTimeWeightedStats(points, base, base.Add(60*time.Minute), 30*time.Minute)
	if !gapStats.DataIncomplete {
		t.Fatalf("expected DataIncomplete=true when gap exceeds maxGap")
	}
}

func TestComputeHouseIndoorSummary_ExcludesOutdoorAndPatio(t *testing.T) {
	now := time.Now().UTC()
	spaces := []SpaceOverview{
		{
			ID: uuid.New(), Name: "Living Area", ZoneType: ZoneIndoor, Status: SpaceStatusOnline,
			LatestReadings: []MetricReadingView{{MetricType: MetricTemperature, Value: 21.0, QualityStatus: QualityOK, ObservedAtUTC: now}},
		},
		{
			ID: uuid.New(), Name: "Study", ZoneType: ZoneIndoor, Status: SpaceStatusOnline,
			LatestReadings: []MetricReadingView{{MetricType: MetricTemperature, Value: 23.0, QualityStatus: QualityOK, ObservedAtUTC: now}},
		},
		{
			ID: uuid.New(), Name: "Covered Patio", ZoneType: ZoneShelteredOutdoor, Status: SpaceStatusOnline,
			LatestReadings: []MetricReadingView{{MetricType: MetricTemperature, Value: 5.0, QualityStatus: QualityOK, ObservedAtUTC: now}},
		},
		{
			ID: uuid.New(), Name: "Garden North", ZoneType: ZoneOutdoor, Status: SpaceStatusOnline,
			LatestReadings: []MetricReadingView{{MetricType: MetricTemperature, Value: 2.0, QualityStatus: QualityOK, ObservedAtUTC: now}},
		},
	}

	summary := ComputeHouseIndoorSummary(spaces)
	if summary.IncludedSpaceCount != 2 {
		t.Fatalf("expected 2 indoor spaces, got %d", summary.IncludedSpaceCount)
	}
	if summary.AverageTemperatureC == nil || *summary.AverageTemperatureC != 22.0 {
		t.Fatalf("expected indoor average 22.0, got %v", summary.AverageTemperatureC)
	}
	if summary.MinTemperatureC == nil || *summary.MinTemperatureC != 21.0 {
		t.Fatalf("expected indoor min 21.0, got %v", summary.MinTemperatureC)
	}
	if summary.MaxTemperatureC == nil || *summary.MaxTemperatureC != 23.0 {
		t.Fatalf("expected indoor max 23.0, got %v", summary.MaxTemperatureC)
	}
	if summary.EvidenceType != EvidenceDerived {
		t.Fatalf("expected derived evidence type, got %s", summary.EvidenceType)
	}
}

func TestEvaluateTemperatureAdvisory(t *testing.T) {
	outCool := 18.0
	msg, ev, delta := EvaluateTemperatureAdvisory(24.5, &outCool, ZoneIndoor)
	if msg == nil || ev == nil || delta == nil {
		t.Fatal("expected advisory for warm indoor space with cooler outdoor air")
	}
	if !strings.Contains(*msg, "Cooling potential") {
		t.Fatalf("expected cooling potential message, got %q", *msg)
	}
	if *ev != EvidenceDerived || *delta != 6.5 {
		t.Fatalf("unexpected evidence=%v delta=%v", *ev, *delta)
	}

	// Outdoor space must never receive an indoor ventilation advisory.
	if m, _, _ := EvaluateTemperatureAdvisory(25.0, &outCool, ZoneOutdoor); m != nil {
		t.Fatalf("expected nil advisory for outdoor zone, got %q", *m)
	}
}
