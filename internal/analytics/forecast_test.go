package analytics_test

import (
	"math"
	"testing"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/analytics"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/weather"
)

func TestUC04_ForecastAndOptimalCoolingWindow(t *testing.T) {
	now := time.Date(2026, 7, 15, 16, 0, 0, 0, time.UTC)

	// Generate 48h of realistic warm summer indoor history (~24.5°C peak).
	var history []domain.TimeSeriesPoint
	for i := -48; i <= 0; i++ {
		ts := now.Add(time.Duration(i) * time.Hour)
		val := 23.5 + 1.5*math.Cos(2*math.Pi*(float64(ts.Hour())-16.0)/24.0)
		history = append(history, domain.TimeSeriesPoint{
			ObservedAtUTC: ts,
			Value:         val,
			RawValue:      val,
			QualityStatus: domain.QualityOK,
		})
	}

	// Weather forecast: hot right now (27°C), cooling down to 16°C overnight!
	var hourly []weather.HourlyPoint
	for h := 1; h <= 12; h++ {
		ts := now.Add(time.Duration(h) * time.Hour)
		outTemp := 27.0 - float64(h)*1.1 // drops below 20°C after 7h
		hourly = append(hourly, weather.HourlyPoint{
			TimeUTC:      ts,
			TemperatureC: outTemp,
			EvidenceType: domain.EvidenceForecast,
		})
	}

	snap := weather.ForecastSnapshot{
		Provider:     "open-meteo",
		Status:       weather.StatusOK,
		FetchedAtUTC: &now,
		Hourly:       hourly,
	}

	res := analytics.AnalyzeSpace(domain.ZoneIndoor, history, nil, nil, snap, now)
	if res.LowDataBasis {
		t.Fatal("expected sufficient data basis for 48h history")
	}
	if len(res.Forecast) != 12 {
		t.Fatalf("expected 12 forecast points, got %d", len(res.Forecast))
	}
	if len(res.OptimalWindows) == 0 {
		t.Fatal("expected at least one upcoming optimal cooling window (UC-04)")
	}
	if res.OptimalWindows[0].EvidenceType != domain.EvidenceForecast {
		t.Fatalf("expected forecast evidenceType, got %s", res.OptimalWindows[0].EvidenceType)
	}
}

func TestForecastBeatsOrMatchesPersistenceBaseline(t *testing.T) {
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	sim := func(ts time.Time) float64 {
		return 21.5 + 2.0*math.Cos(2*math.Pi*(float64(ts.Hour())-16.0)/24.0)
	}

	var train []domain.TimeSeriesPoint
	for i := -72; i <= 0; i++ {
		ts := now.Add(time.Duration(i) * time.Hour)
		v := sim(ts)
		train = append(train, domain.TimeSeriesPoint{ObservedAtUTC: ts, Value: v, RawValue: v, QualityStatus: domain.QualityOK})
	}

	res := analytics.AnalyzeSpace(domain.ZoneIndoor, train, nil, nil, weather.ForecastSnapshot{Status: weather.StatusUnconfigured}, now)
	var modelAE, persistAE float64
	lastVal := train[len(train)-1].Value
	for _, pt := range res.Forecast {
		actual := sim(pt.TimeUTC)
		modelAE += math.Abs(pt.PredictedTempC - actual)
		persistAE += math.Abs(lastVal - actual)
	}
	modelMAE := modelAE / float64(len(res.Forecast))
	persistMAE := persistAE / float64(len(res.Forecast))
	if modelMAE >= persistMAE {
		t.Fatalf("expected classical diurnal+trend model MAE (%.3f) < persistence baseline MAE (%.3f)", modelMAE, persistMAE)
	}
}

func TestEstimatedVentilationAndAnomalyDetection(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	outC := 8.0
	history := []domain.TimeSeriesPoint{
		{ObservedAtUTC: now.Add(-30 * time.Minute), Value: 22.0, RawValue: 22.0, QualityStatus: domain.QualityOK},
		{ObservedAtUTC: now.Add(-20 * time.Minute), Value: 20.2, RawValue: 20.2, QualityStatus: domain.QualityOK}, // -1.8°C drop -> estimated ventilation
		{ObservedAtUTC: now.Add(-10 * time.Minute), Value: 23.5, RawValue: 23.5, QualityStatus: domain.QualityOK}, // +3.3°C jump -> anomaly
	}

	res := analytics.AnalyzeSpace(domain.ZoneIndoor, history, &outC, nil, weather.ForecastSnapshot{Status: weather.StatusUnconfigured}, now)
	if len(res.EstimatedSessions) != 1 || res.EstimatedSessions[0].EvidenceType != domain.EvidenceEstimated {
		t.Fatalf("expected 1 estimated ventilation event, got %+v", res.EstimatedSessions)
	}
	if len(res.Anomalies) != 1 {
		t.Fatalf("expected 1 anomaly event, got %+v", res.Anomalies)
	}
}
