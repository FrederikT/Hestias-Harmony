package domain

import (
	"fmt"
)

// EvaluateVentilation runs the deterministic, explainable, conflict-aware ventilation
// decision engine for an indoor space (FR-020..FR-026, FR-029).
// It returns nil for outdoor and sheltered_outdoor zones, degrades cleanly to
// temperature-only mode, and never claims verified window state or CO2 quality without sensors.
func EvaluateVentilation(
	zone ZoneType,
	readings []MetricReadingView,
	outdoorReadings []MetricReadingView,
	profile *ComfortProfile,
	activeSession *VentilationSession,
) *VentilationRecommendation {
	if zone != ZoneIndoor {
		return nil
	}

	eff := DefaultBaselineProfile()
	if profile != nil {
		eff = *profile
	}
	hystT := eff.HysteresisTempC
	if hystT <= 0 {
		hystT = 0.4
	}

	inTemp, hasInTemp := findReading(readings, MetricTemperature)
	if !hasInTemp || inTemp.QualityStatus != QualityOK {
		return &VentilationRecommendation{
			Action:       ActionMonitor,
			Goals:        []string{},
			Priority:     0,
			Reasons:      []string{"No valid indoor temperature available; ventilation recommendation paused."},
			EvidenceType: EvidenceDerived,
		}
	}

	outTemp, hasOutTemp := findReading(outdoorReadings, MetricTemperature)
	validOutTemp := hasOutTemp && outTemp.QualityStatus == QualityOK

	// Psychrometric dehumidification branch (ONLY when both indoor & outdoor RH are valid; FR-025)
	inRH, hasInRH := findReading(readings, MetricRelativeHumidity)
	outRH, hasOutRH := findReading(outdoorReadings, MetricRelativeHumidity)
	var psych *DehumidificationResult
	if hasInRH && inRH.QualityStatus == QualityOK && hasOutRH && outRH.QualityStatus == QualityOK && validOutTemp {
		res := EvaluateDehumidification(inTemp.Value, inRH.Value, outTemp.Value, outRH.Value, eff.HysteresisAbsHumidityGm3)
		psych = &res
	}

	// Active manual session evaluation (FR-029, UC-03)
	if activeSession != nil && activeSession.EndedAtUTC == nil {
		return evaluateActiveSession(activeSession, inTemp.Value, validOutTemp, outTemp.Value, eff, psych)
	}

	rec := &VentilationRecommendation{
		Action:         ActionMonitor,
		Goals:          make([]string, 0, 3),
		Reasons:        make([]string, 0, 4),
		Conflicts:      make([]string, 0, 2),
		EvidenceType:   EvidenceDerived,
		Psychrometrics: psych,
	}

	// 1. CO2 / air quality trigger (only when CO2 sensor is present)
	co2Need := false
	co2, hasCO2 := findReading(readings, MetricCO2)
	validCO2 := hasCO2 && co2.QualityStatus == QualityOK
	if validCO2 {
		maxCO2 := 1000.0
		if eff.CO2MaxPPM != nil {
			maxCO2 = *eff.CO2MaxPPM
		}
		if co2.Value > maxCO2 {
			co2Need = true
			rec.Goals = append(rec.Goals, "air_quality")
			rec.Reasons = append(rec.Reasons, fmt.Sprintf("Measured CO₂ (%.0f ppm) exceeds %.0f ppm limit.", co2.Value, maxCO2))
			rec.Priority = maxInt(rec.Priority, 85)
		}
	}

	// 2. Dehumidification trigger (only when RH sensors + psychrometrics are available)
	dehumidNeed := false
	validInRH := hasInRH && inRH.QualityStatus == QualityOK
	if validInRH {
		maxRH := 60.0
		if eff.HumidityMaxPct != nil {
			maxRH = *eff.HumidityMaxPct
		}
		if inRH.Value > maxRH {
			if psych != nil && psych.Beneficial {
				dehumidNeed = true
				rec.Goals = append(rec.Goals, "dehumidification")
				rec.Reasons = append(rec.Reasons, psych.Explanation)
				rec.Priority = maxInt(rec.Priority, 75)
			} else if psych != nil {
				rec.Conflicts = append(rec.Conflicts, "Indoor humidity is elevated, but outdoor absolute humidity is not lower—ventilation would not effectively dehumidify.")
			}
		}
	}

	// 3. Temperature cooling / thermal protection trigger (always available in temperature-only mode)
	coolingOpportunity := false
	tooWarm := inTemp.Value > eff.TempMaxC+hystT
	if tooWarm {
		if validOutTemp && (inTemp.Value-outTemp.Value) >= 1.5 {
			coolingOpportunity = true
			rec.Goals = append(rec.Goals, "cooling")
			rec.Reasons = append(rec.Reasons, fmt.Sprintf(
				"Indoor %.1f °C exceeds %s target max %.1f °C and outdoor air is %.1f °C cooler (%.1f °C).",
				inTemp.Value, eff.Name, eff.TempMaxC, inTemp.Value-outTemp.Value, outTemp.Value,
			))
			rec.Priority = maxInt(rec.Priority, 70)
			if psych != nil && !psych.Beneficial && psych.DeltaGm3 < -1.0 {
				rec.Conflicts = append(rec.Conflicts, fmt.Sprintf(
					"Goal conflict: cooling is possible, but outdoor air carries more absolute moisture (%.1f vs %.1f g/m³).",
					psych.OutdoorAbsHumidityGm3, psych.IndoorAbsHumidityGm3,
				))
			}
		} else if validOutTemp {
			rec.Reasons = append(rec.Reasons, fmt.Sprintf(
				"Indoor %.1f °C is warm, but outdoor air (%.1f °C) is not sufficiently cooler for cooling ventilation.",
				inTemp.Value, outTemp.Value,
			))
			if !co2Need && !dehumidNeed {
				rec.Action = ActionAvoidVentilate
				rec.Priority = 40
				return rec
			}
			rec.Conflicts = append(rec.Conflicts, "Air quality/dehumidification requires ventilation despite warm outdoor air; keep duration brief.")
		} else {
			rec.Reasons = append(rec.Reasons, fmt.Sprintf(
				"Indoor %.1f °C exceeds target max %.1f °C; no valid outdoor reference to evaluate cooling efficiency.",
				inTemp.Value, eff.TempMaxC,
			))
			if !co2Need && !dehumidNeed {
				return rec
			}
		}
	}

	if co2Need || dehumidNeed || coolingOpportunity {
		rec.Action = ActionVentilateNow
		if !validInRH && !validCO2 {
			rec.Reasons = append(rec.Reasons, "Temperature-only basis: humidity and CO₂ are not measured for this space.")
		}
		return rec
	}

	if inTemp.Value > eff.TempMaxC {
		rec.Reasons = append(rec.Reasons, fmt.Sprintf(
			"Indoor %.1f °C is slightly above %s target max %.1f °C (within %.1f °C hysteresis band).",
			inTemp.Value, eff.Name, eff.TempMaxC, hystT,
		))
		return rec
	}

	if inTemp.Value < eff.TempMinC {
		if validOutTemp && outTemp.Value < inTemp.Value {
			rec.Action = ActionAvoidVentilate
			rec.Priority = 25
			rec.Reasons = append(rec.Reasons, fmt.Sprintf(
				"Indoor %.1f °C is below %s target min %.1f °C and outdoor air is colder (%.1f °C); avoid prolonged ventilation.",
				inTemp.Value, eff.Name, eff.TempMinC, outTemp.Value,
			))
			return rec
		}
		rec.Reasons = append(rec.Reasons, fmt.Sprintf(
			"Indoor %.1f °C is below %s target min %.1f °C.",
			inTemp.Value, eff.Name, eff.TempMinC,
		))
		return rec
	}

	rec.Reasons = append(rec.Reasons, fmt.Sprintf(
		"Indoor %.1f °C is within %s target range (%.1f–%.1f °C).",
		inTemp.Value, eff.Name, eff.TempMinC, eff.TempMaxC,
	))
	return rec
}

func evaluateActiveSession(
	session *VentilationSession,
	inTempC float64,
	validOutTemp bool,
	outTempC float64,
	profile ComfortProfile,
	psych *DehumidificationResult,
) *VentilationRecommendation {
	targetTemp := profile.TempMaxC
	if session.TargetTempC != nil {
		targetTemp = *session.TargetTempC
	}

	rec := &VentilationRecommendation{
		Action:         ActionMonitor,
		Goals:          []string{session.Goal},
		Reasons:        make([]string, 0, 3),
		EvidenceType:   EvidenceDerived,
		Psychrometrics: psych,
	}

	// Temperature-based goal reached (UC-03)
	if session.Goal == "cooling" && inTempC <= targetTemp {
		rec.Action = ActionStopVentilation
		rec.Priority = 90
		rec.Reasons = append(rec.Reasons, fmt.Sprintf(
			"Target temperature reached (%.1f °C <= %.1f °C). Consider ending the ventilation session. (Temperature-only goal assessment; window state is not sensor-verified.)",
			inTempC, targetTemp,
		))
		return rec
	}

	// Outdoor conditions deteriorated during cooling session
	if session.Goal == "cooling" && validOutTemp && outTempC >= inTempC {
		rec.Action = ActionStopVentilation
		rec.Priority = 85
		rec.Reasons = append(rec.Reasons, fmt.Sprintf(
			"Outdoor air (%.1f °C) is no longer cooler than indoors (%.1f °C); continuing ventilation will not cool the room.",
			outTempC, inTempC,
		))
		return rec
	}

	// Dehumidification session no longer beneficial
	if session.Goal == "dehumidification" && psych != nil && !psych.Beneficial {
		rec.Action = ActionStopVentilation
		rec.Priority = 80
		rec.Reasons = append(rec.Reasons, psych.Explanation)
		return rec
	}

	// Ongoing session status
	if session.StartTempC != nil {
		delta := inTempC - *session.StartTempC
		if session.Goal == "cooling" {
			rec.Reasons = append(rec.Reasons, fmt.Sprintf(
				"Active cooling session in progress: temperature changed by %+.1f °C (now %.1f °C; target <= %.1f °C).",
				delta, inTempC, targetTemp,
			))
		} else {
			rec.Reasons = append(rec.Reasons, fmt.Sprintf(
				"Active %s session in progress: temperature changed by %+.1f °C (now %.1f °C).",
				session.Goal, delta, inTempC,
			))
		}
	} else {
		rec.Reasons = append(rec.Reasons, fmt.Sprintf("Active %s session in progress (current %.1f °C).", session.Goal, inTempC))
	}
	return rec
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
