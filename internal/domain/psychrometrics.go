package domain

import (
	"fmt"
	"math"
)

// SaturationVaporPressureHPa computes saturation vapor pressure in hPa using the
// Alduchov-Eskridge (1996) Magnus formulation, accurate within 0.4% for -40..+50 °C.
func SaturationVaporPressureHPa(tempC float64) float64 {
	return 6.1094 * math.Exp((17.625*tempC)/(tempC+243.04))
}

// AbsoluteHumidityGm3 computes absolute humidity in g/m³ from temperature (°C)
// and relative humidity (0..100 %).
func AbsoluteHumidityGm3(tempC, relHumidityPct float64) float64 {
	rh := clamp(relHumidityPct, 0.0, 100.0)
	es := SaturationVaporPressureHPa(tempC)
	e := (rh / 100.0) * es
	return (216.7 * e) / (tempC + 273.15)
}

// DewPointC computes dew point temperature in °C from temperature (°C) and relative humidity (%).
func DewPointC(tempC, relHumidityPct float64) float64 {
	rh := clamp(relHumidityPct, 0.1, 100.0)
	gamma := math.Log(rh/100.0) + (17.625*tempC)/(tempC+243.04)
	return (243.04 * gamma) / (17.625 - gamma)
}

// EvaluateDehumidification compares indoor vs. outdoor absolute humidity (g/m³) with hysteresis.
// It NEVER relies on relative humidity percentage alone (FR-025).
func EvaluateDehumidification(inTempC, inRH, outTempC, outRH, hysteresisGm3 float64) DehumidificationResult {
	if hysteresisGm3 <= 0 {
		hysteresisGm3 = 0.8
	}
	inAH := AbsoluteHumidityGm3(inTempC, inRH)
	outAH := AbsoluteHumidityGm3(outTempC, outRH)
	delta := inAH - outAH
	inDP := DewPointC(inTempC, inRH)
	outDP := DewPointC(outTempC, outRH)
	beneficial := delta >= hysteresisGm3

	var explanation string
	if beneficial {
		explanation = fmt.Sprintf(
			"Outdoor air holds %.1f g/m³ less moisture than indoors (%.1f vs %.1f g/m³; dew points %.1f °C vs %.1f °C), so ventilation can dehumidify.",
			delta, outAH, inAH, outDP, inDP,
		)
	} else {
		explanation = fmt.Sprintf(
			"Outdoor air does not offer sufficient dehumidification (outdoor %.1f g/m³ vs indoor %.1f g/m³, delta %.1f g/m³ < %.1f g/m³ threshold).",
			outAH, inAH, delta, hysteresisGm3,
		)
	}

	return DehumidificationResult{
		IndoorAbsHumidityGm3:  round2(inAH),
		OutdoorAbsHumidityGm3: round2(outAH),
		DeltaGm3:              round2(delta),
		IndoorDewPointC:       round2(inDP),
		OutdoorDewPointC:      round2(outDP),
		Beneficial:            beneficial,
		Explanation:           explanation,
	}
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
