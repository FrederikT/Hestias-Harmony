package domain

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// ComputeTimeWeightedStats computes min, max, and trapezoidal time-weighted average
// over valid ("ok") samples within [from, to]. Irregular Zigbee reporting intervals
// are weighted by elapsed duration; gaps exceeding maxGap are excluded from the
// integral and flag DataIncomplete (FR-033, Quality Rule 6).
func ComputeTimeWeightedStats(points []TimeSeriesPoint, from, to time.Time, maxGap time.Duration) HistoryStats {
	valid := make([]TimeSeriesPoint, 0, len(points))
	for _, p := range points {
		if p.QualityStatus != QualityOK {
			continue
		}
		if math.IsNaN(p.Value) || math.IsInf(p.Value, 0) {
			continue
		}
		valid = append(valid, p)
	}

	if len(valid) == 0 {
		return HistoryStats{
			SampleCount:    0,
			DataIncomplete: true,
		}
	}

	sort.Slice(valid, func(i, j int) bool {
		return valid[i].ObservedAtUTC.Before(valid[j].ObservedAtUTC)
	})

	minVal := valid[0].Value
	maxVal := valid[0].Value
	for _, p := range valid[1:] {
		if p.Value < minVal {
			minVal = p.Value
		}
		if p.Value > maxVal {
			maxVal = p.Value
		}
	}

	if len(valid) == 1 {
		v := round2(valid[0].Value)
		minR := round2(minVal)
		maxR := round2(maxVal)
		return HistoryStats{
			Min:             &minR,
			Max:             &maxR,
			TimeWeightedAvg: &v,
			SampleCount:     1,
			DataIncomplete:  to.Sub(from) > maxGap,
		}
	}

	var weightedSum float64
	var coveredSeconds float64
	incomplete := false

	// Check leading and trailing boundary gaps.
	if valid[0].ObservedAtUTC.Sub(from) > maxGap {
		incomplete = true
	}
	if to.Sub(valid[len(valid)-1].ObservedAtUTC) > maxGap {
		incomplete = true
	}

	for i := 0; i < len(valid)-1; i++ {
		dt := valid[i+1].ObservedAtUTC.Sub(valid[i].ObservedAtUTC)
		if dt <= 0 {
			continue
		}
		if maxGap > 0 && dt > maxGap {
			incomplete = true
			continue
		}
		sec := dt.Seconds()
		weightedSum += ((valid[i].Value + valid[i+1].Value) / 2.0) * sec
		coveredSeconds += sec
	}

	var avg float64
	if coveredSeconds > 0 {
		avg = weightedSum / coveredSeconds
	} else {
		// Fallback to arithmetic mean if every single pair exceeded maxGap.
		var sum float64
		for _, p := range valid {
			sum += p.Value
		}
		avg = sum / float64(len(valid))
		incomplete = true
	}

	minR := round2(minVal)
	maxR := round2(maxVal)
	avgR := round2(avg)

	return HistoryStats{
		Min:             &minR,
		Max:             &maxR,
		TimeWeightedAvg: &avgR,
		SampleCount:     len(valid),
		DataIncomplete:  incomplete,
	}
}

// ComputeHouseIndoorSummary aggregates strictly indoor spaces with valid, fresh
// temperature readings. Outdoor and sheltered outdoor spaces are never included (FR-003).
func ComputeHouseIndoorSummary(spaces []SpaceOverview) IndoorSummary {
	summary := IndoorSummary{
		EvidenceType: EvidenceDerived,
	}

	var sum float64
	var minV, maxV float64
	indoorTotal := 0
	included := 0

	for _, s := range spaces {
		if s.ZoneType != ZoneIndoor {
			continue
		}
		indoorTotal++
		if s.Status != SpaceStatusOnline {
			summary.DataIncomplete = true
			continue
		}
		temp, ok := findReading(s.LatestReadings, MetricTemperature)
		if !ok || temp.QualityStatus != QualityOK {
			summary.DataIncomplete = true
			continue
		}
		if included == 0 {
			minV = temp.Value
			maxV = temp.Value
		} else {
			if temp.Value < minV {
				minV = temp.Value
			}
			if temp.Value > maxV {
				maxV = temp.Value
			}
		}
		sum += temp.Value
		included++
	}

	summary.IncludedSpaceCount = included
	if indoorTotal == 0 || included == 0 {
		summary.DataIncomplete = true
		return summary
	}

	avgR := round2(sum / float64(included))
	minR := round2(minV)
	maxR := round2(maxV)
	summary.AverageTemperatureC = &avgR
	summary.MinTemperatureC = &minR
	summary.MaxTemperatureC = &maxR
	return summary
}

// EvaluateTemperatureAdvisory produces a deterministic, explainable temperature-only
// recommendation for M1 (FR-005, FR-020, FR-026). It never applies indoor ventilation
// logic to outdoor/sheltered spaces and never claims air quality or window state.
func EvaluateTemperatureAdvisory(indoorTempC float64, outdoorTempC *float64, zone ZoneType) (*string, *EvidenceType, *float64) {
	if zone != ZoneIndoor {
		return nil, nil, nil
	}

	ev := EvidenceDerived
	if outdoorTempC == nil {
		msg := fmt.Sprintf("Temperature-only reading (%.1f °C); no outdoor reference available for cooling comparison.", indoorTempC)
		return &msg, &ev, nil
	}

	delta := round2(indoorTempC - *outdoorTempC)
	var msg string
	switch {
	case indoorTempC >= 23.0 && delta >= 1.5:
		msg = fmt.Sprintf("Cooling potential: outdoor air is %.1f °C cooler than indoors (%.1f °C vs %.1f °C). Temperature-only assessment.", delta, indoorTempC, *outdoorTempC)
	case indoorTempC >= 23.0 && delta >= 0.5:
		msg = fmt.Sprintf("Warm indoors (%.1f °C), but outdoor air (%.1f °C) offers only minor cooling (%.1f °C delta). Temperature-only assessment.", indoorTempC, *outdoorTempC, delta)
	case indoorTempC >= 23.0:
		msg = fmt.Sprintf("Avoid cooling ventilation now: outdoor air (%.1f °C) is not cooler than indoors (%.1f °C). Temperature-only assessment.", *outdoorTempC, indoorTempC)
	case indoorTempC <= 18.0 && *outdoorTempC < indoorTempC:
		msg = fmt.Sprintf("Space is cool (%.1f °C) and outdoor air is colder (%.1f °C); keep ventilation brief to limit heat loss. Temperature-only assessment.", indoorTempC, *outdoorTempC)
	case indoorTempC <= 18.0:
		msg = fmt.Sprintf("Space is cool (%.1f °C), while outdoor air is milder (%.1f °C). Temperature-only assessment.", indoorTempC, *outdoorTempC)
	default:
		msg = fmt.Sprintf("Indoor temperature (%.1f °C) is within baseline range; outdoor delta %.1f °C. Temperature-only assessment.", indoorTempC, delta)
	}
	return &msg, &ev, &delta
}

func findReading(readings []MetricReadingView, metric MetricType) (MetricReadingView, bool) {
	for _, r := range readings {
		if r.MetricType == metric {
			return r, true
		}
	}
	return MetricReadingView{}, false
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
