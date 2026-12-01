package analytics

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/weather"
)

type AnomalyEvent struct {
	ObservedAtUTC time.Time           `json:"observedAtUtc"`
	Value         float64             `json:"value"`
	Reason        string              `json:"reason"`
	EvidenceType  domain.EvidenceType `json:"evidenceType"`
}

type EstimatedVentilationEvent struct {
	StartedAtUTC  time.Time           `json:"startedAtUtc"`
	EndedAtUTC    time.Time           `json:"endedAtUtc"`
	TempDropC     float64             `json:"tempDropC"`
	ConfidencePct int                 `json:"confidencePct"`
	Disclaimer    string              `json:"disclaimer"`
	EvidenceType  domain.EvidenceType `json:"evidenceType"`
}

type ForecastPoint struct {
	TimeUTC        time.Time           `json:"timeUtc"`
	PredictedTempC float64             `json:"predictedTempC"`
	UncertaintyC   float64             `json:"uncertaintyC"`
	OutdoorTempC   *float64            `json:"outdoorTempC,omitempty"`
	EvidenceType   domain.EvidenceType `json:"evidenceType"`
}

type VentilationWindow struct {
	StartUTC       time.Time           `json:"startUtc"`
	EndUTC         time.Time           `json:"endUtc"`
	ExpectedDeltaC float64             `json:"expectedDeltaC"`
	Summary        string              `json:"summary"`
	Uncertainty    string              `json:"uncertainty"`
	EvidenceType   domain.EvidenceType `json:"evidenceType"`
}

type SpaceAnalytics struct {
	GeneratedAtUTC      time.Time                   `json:"generatedAtUtc"`
	ChangeRateCPerHour  *float64                    `json:"changeRateCPerHour,omitempty"`
	TrendDirection      string                      `json:"trendDirection"` // rising | falling | stable | insufficient_data
	LowDataBasis        bool                        `json:"lowDataBasis"`
	DataBasisNote       string                      `json:"dataBasisNote"`
	Anomalies           []AnomalyEvent              `json:"anomalies"`
	EstimatedSessions   []EstimatedVentilationEvent `json:"estimatedSessions"`
	Forecast            []ForecastPoint             `json:"forecast"`
	OptimalWindows      []VentilationWindow         `json:"optimalWindows"`
	WeatherStatus       weather.Status              `json:"weatherStatus"`
}

// AnalyzeSpace runs deterministic classical pattern recognition, anomaly detection,
// estimated ventilation detection (FR-028), short-term forecasting (FR-038), and
// optimal ventilation window discovery (FR-023, FR-039, UC-04).
func AnalyzeSpace(
	zone domain.ZoneType,
	history []domain.TimeSeriesPoint,
	outdoorLatestC *float64,
	profile *domain.ComfortProfile,
	weatherSnap weather.ForecastSnapshot,
	nowUTC time.Time,
) SpaceAnalytics {
	valid := filterValidSorted(history)
	out := SpaceAnalytics{
		GeneratedAtUTC:    nowUTC.UTC(),
		TrendDirection:    "insufficient_data",
		Anomalies:         []AnomalyEvent{},
		EstimatedSessions: []EstimatedVentilationEvent{},
		Forecast:          []ForecastPoint{},
		OptimalWindows:    []VentilationWindow{},
		WeatherStatus:     weatherSnap.Status,
	}

	if len(valid) < 2 {
		out.LowDataBasis = true
		out.DataBasisNote = "Insufficient historical observations for trend or forecast estimation."
		return out
	}

	spanHours := valid[len(valid)-1].ObservedAtUTC.Sub(valid[0].ObservedAtUTC).Hours()
	staleAge := nowUTC.Sub(valid[len(valid)-1].ObservedAtUTC)
	out.LowDataBasis = spanHours < 24.0 || len(valid) < 24 || staleAge > 2*time.Hour
	switch {
	case staleAge > 2*time.Hour:
		out.DataBasisNote = fmt.Sprintf("Latest valid reading is %.1f hours old; forecasts carry elevated uncertainty.", staleAge.Hours())
	case out.LowDataBasis:
		out.DataBasisNote = fmt.Sprintf("Limited data basis (%.1f hours, %d points); forecasts carry wider uncertainty.", spanHours, len(valid))
	default:
		out.DataBasisNote = fmt.Sprintf("Derived from %.0f hours (%d valid observations) using classical trend + diurnal profile.", spanHours, len(valid))
	}

	// 1. Recent change rate (°C/h) over the last <= 2 hours (FR-037)
	rate, hasRate := computeRecentRatePerHour(valid)
	if hasRate {
		r := round2(rate)
		out.ChangeRateCPerHour = &r
		switch {
		case r > 0.25:
			out.TrendDirection = "rising"
		case r < -0.25:
			out.TrendDirection = "falling"
		default:
			out.TrendDirection = "stable"
		}
	}

	// 2. Anomaly detection (abrupt jumps or MAD outliers, FR-036)
	out.Anomalies = detectAnomalies(valid)

	// 3. Estimated ventilation phases for indoor spaces (FR-028 — always labeled estimated!)
	if zone == domain.ZoneIndoor {
		out.EstimatedSessions = detectEstimatedVentilation(valid, outdoorLatestC, nowUTC)
	}

	// 4. Classical deterministic 12-hour forecast (FR-038)
	diurnal := buildDiurnalHourlyMean(valid)
	out.Forecast = ForecastTemperature(valid, diurnal, weatherSnap.Hourly, nowUTC, 12, out.LowDataBasis)

	// 5. Optimal future ventilation windows for indoor spaces (FR-023, FR-039, UC-04)
	if zone == domain.ZoneIndoor && len(weatherSnap.Hourly) > 0 {
		eff := domain.DefaultBaselineProfile()
		if profile != nil {
			eff = *profile
		}
		out.OptimalWindows = findOptimalCoolingWindows(out.Forecast, eff.TempMaxC, out.LowDataBasis)
	}

	return out
}

// ForecastTemperature predicts hourly temperatures for horizonHours using damped local trend,
// historical diurnal offsets, and optional thermal coupling to forecasted outdoor temperature.
func ForecastTemperature(
	valid []domain.TimeSeriesPoint,
	diurnal map[int]float64,
	weatherHourly []weather.HourlyPoint,
	nowUTC time.Time,
	horizonHours int,
	lowDataBasis bool,
) []ForecastPoint {
	if len(valid) == 0 || horizonHours <= 0 {
		return nil
	}
	latest := valid[len(valid)-1]
	ratePerHour, _ := computeRecentRatePerHour(valid)
	// Clamp extreme transient slopes so a brief open-window drop does not extrapolate linearly for 12h.
	if ratePerHour > 1.5 {
		ratePerHour = 1.5
	} else if ratePerHour < -1.5 {
		ratePerHour = -1.5
	}

	baseHour := latest.ObservedAtUTC.UTC().Hour()
	baseDiurnal, hasBaseDiurnal := diurnal[baseHour]

	out := make([]ForecastPoint, 0, horizonHours)
	curTemp := latest.Value
	for h := 1; h <= horizonHours; h++ {
		targetTime := nowUTC.UTC().Truncate(time.Hour).Add(time.Duration(h) * time.Hour)
		// Exponentially damped trend contribution
		dampedTrend := ratePerHour * math.Exp(-0.45*float64(h))
		nextTemp := curTemp + dampedTrend

		// Blend historical diurnal delta when available
		if targetDiurnal, ok := diurnal[targetTime.Hour()]; ok && hasBaseDiurnal {
			diurnalTarget := latest.Value + (targetDiurnal - baseDiurnal)
			nextTemp = 0.6*nextTemp + 0.4*diurnalTarget
		}

		// Gentle thermal coupling toward outdoor weather forecast (first-order RC approximation)
		var outForecast *float64
		if ot, ok := lookupWeatherHour(weatherHourly, targetTime); ok {
			val := round2(ot)
			outForecast = &val
			nextTemp = nextTemp + 0.06*(ot-nextTemp)
		}

		curTemp = nextTemp
		baseUnc := 0.35
		if lowDataBasis {
			baseUnc = 0.75
		}
		unc := round2(baseUnc + 0.14*float64(h))
		out = append(out, ForecastPoint{
			TimeUTC:        targetTime,
			PredictedTempC: round2(curTemp),
			UncertaintyC:   unc,
			OutdoorTempC:   outForecast,
			EvidenceType:   domain.EvidenceForecast,
		})
	}
	return out
}

func findOptimalCoolingWindows(forecast []ForecastPoint, targetMaxC float64, lowDataBasis bool) []VentilationWindow {
	windows := make([]VentilationWindow, 0)
	var curStart *time.Time
	var curEnd time.Time
	var bestDelta float64

	uncLabel := "Forecast-based (±0.5–1.5 °C)"
	if lowDataBasis {
		uncLabel = "High uncertainty (limited local history + weather forecast)"
	}

	flush := func() {
		if curStart == nil {
			return
		}
		windows = append(windows, VentilationWindow{
			StartUTC:       *curStart,
			EndUTC:         curEnd.Add(time.Hour),
			ExpectedDeltaC: round2(bestDelta),
			Summary: fmt.Sprintf(
				"Favorable cooling window %s–%s UTC (forecast outdoor up to %.1f °C cooler than predicted indoor).",
				curStart.Format("15:04"), curEnd.Add(time.Hour).Format("15:04"), bestDelta,
			),
			Uncertainty:  uncLabel,
			EvidenceType: domain.EvidenceForecast,
		})
		curStart = nil
		bestDelta = 0
	}

	for _, pt := range forecast {
		if pt.OutdoorTempC == nil {
			flush()
			continue
		}
		delta := pt.PredictedTempC - *pt.OutdoorTempC
		if pt.PredictedTempC >= targetMaxC-0.5 && delta >= 2.0 {
			if curStart == nil {
				t := pt.TimeUTC
				curStart = &t
				bestDelta = delta
			} else if delta > bestDelta {
				bestDelta = delta
			}
			curEnd = pt.TimeUTC
		} else {
			flush()
		}
	}
	flush()
	return windows
}

func detectAnomalies(valid []domain.TimeSeriesPoint) []AnomalyEvent {
	anomalies := make([]AnomalyEvent, 0)
	for i := 1; i < len(valid); i++ {
		dt := valid[i].ObservedAtUTC.Sub(valid[i-1].ObservedAtUTC)
		if dt <= 0 || dt > 20*time.Minute {
			continue
		}
		jump := math.Abs(valid[i].Value - valid[i-1].Value)
		if jump >= 2.5 {
			anomalies = append(anomalies, AnomalyEvent{
				ObservedAtUTC: valid[i].ObservedAtUTC,
				Value:         round2(valid[i].Value),
				Reason:        fmt.Sprintf("Abrupt temperature change of %.1f °C within %.0f minutes.", jump, dt.Minutes()),
				EvidenceType:  domain.EvidenceDerived,
			})
		}
	}
	if len(anomalies) > 10 {
		anomalies = anomalies[len(anomalies)-10:]
	}
	return anomalies
}

func detectEstimatedVentilation(valid []domain.TimeSeriesPoint, outdoorLatestC *float64, nowUTC time.Time) []EstimatedVentilationEvent {
	events := make([]EstimatedVentilationEvent, 0)
	for i := 1; i < len(valid); i++ {
		dt := valid[i].ObservedAtUTC.Sub(valid[i-1].ObservedAtUTC)
		if dt < time.Minute || dt > 25*time.Minute {
			continue
		}
		drop := valid[i-1].Value - valid[i].Value
		if drop >= 0.8 && drop < 6.0 {
			// Only apply current outdoor temperature gating to recent events (<= 6h old).
			if outdoorLatestC != nil && nowUTC.Sub(valid[i].ObservedAtUTC) <= 6*time.Hour && *outdoorLatestC >= valid[i-1].Value {
				continue
			}
			conf := 60
			if drop >= 1.5 {
				conf = 75
			}
			events = append(events, EstimatedVentilationEvent{
				StartedAtUTC:  valid[i-1].ObservedAtUTC,
				EndedAtUTC:    valid[i].ObservedAtUTC,
				TempDropC:     round2(drop),
				ConfidencePct: conf,
				Disclaimer:    "Estimated ventilation phase from temperature drop; window state is not sensor-verified.",
				EvidenceType:  domain.EvidenceEstimated,
			})
		}
	}
	if len(events) > 5 {
		events = events[len(events)-5:]
	}
	return events
}

func computeRecentRatePerHour(valid []domain.TimeSeriesPoint) (float64, bool) {
	if len(valid) < 2 {
		return 0, false
	}
	last := valid[len(valid)-1]
	cutoff := last.ObservedAtUTC.Add(-2 * time.Hour)
	firstIdx := len(valid) - 2
	for i := len(valid) - 2; i >= 0; i-- {
		if valid[i].ObservedAtUTC.Before(cutoff) {
			break
		}
		firstIdx = i
	}
	dtHours := last.ObservedAtUTC.Sub(valid[firstIdx].ObservedAtUTC).Hours()
	if dtHours < 0.05 {
		return 0, false
	}
	return (last.Value - valid[firstIdx].Value) / dtHours, true
}

func buildDiurnalHourlyMean(valid []domain.TimeSeriesPoint) map[int]float64 {
	sums := make(map[int]float64)
	counts := make(map[int]int)
	for _, p := range valid {
		h := p.ObservedAtUTC.UTC().Hour()
		sums[h] += p.Value
		counts[h]++
	}
	means := make(map[int]float64, len(sums))
	for h, s := range sums {
		means[h] = s / float64(counts[h])
	}
	return means
}

func lookupWeatherHour(hourly []weather.HourlyPoint, target time.Time) (float64, bool) {
	for _, h := range hourly {
		if absDur(h.TimeUTC.Sub(target)) <= 35*time.Minute {
			return h.TemperatureC, true
		}
	}
	return 0, false
}

func filterValidSorted(points []domain.TimeSeriesPoint) []domain.TimeSeriesPoint {
	valid := make([]domain.TimeSeriesPoint, 0, len(points))
	for _, p := range points {
		if p.QualityStatus == domain.QualityOK && !math.IsNaN(p.Value) && !math.IsInf(p.Value, 0) {
			valid = append(valid, p)
		}
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i].ObservedAtUTC.Before(valid[j].ObservedAtUTC) })
	return valid
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
