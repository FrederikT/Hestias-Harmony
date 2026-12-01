package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// DefaultBaselineProfile provides transparent fallback targets when a room has no custom profile yet.
func DefaultBaselineProfile() ComfortProfile {
	return ComfortProfile{
		Name:                     "Default Baseline",
		Season:                   SeasonAll,
		DaysOfWeek:               "mon,tue,wed,thu,fri,sat,sun",
		StartTimeLocal:           "00:00",
		EndTimeLocal:             "23:59",
		Priority:                 0,
		TempMinC:                 19.0,
		TempMaxC:                 23.0,
		HysteresisTempC:          0.4,
		HysteresisAbsHumidityGm3: 0.8,
		Enabled:                  true,
	}
}

// CurrentSeason returns the meteorological season for a local timestamp (Northern Hemisphere default).
func CurrentSeason(t time.Time) Season {
	switch t.Month() {
	case time.June, time.July, time.August:
		return SeasonSummer
	case time.December, time.January, time.February:
		return SeasonWinter
	default:
		return SeasonTransition
	}
}

// SelectActiveProfile chooses the highest-priority enabled profile matching day-of-week,
// season, and local wall-clock time (handling overnight spans like 22:00-07:00) (FR-016, FR-017).
func SelectActiveProfile(profiles []ComfortProfile, nowLocal time.Time) *ComfortProfile {
	season := CurrentSeason(nowLocal)
	dayToken := strings.ToLower(nowLocal.Weekday().String()[:3])
	nowMin := nowLocal.Hour()*60 + nowLocal.Minute()

	var matching []ComfortProfile
	for _, p := range profiles {
		if !p.Enabled {
			continue
		}
		if p.Season != "" && p.Season != SeasonAll && p.Season != season {
			continue
		}
		if !matchesDay(p.DaysOfWeek, dayToken) {
			continue
		}
		if !inLocalWindow(nowMin, p.StartTimeLocal, p.EndTimeLocal) {
			continue
		}
		matching = append(matching, p)
	}
	if len(matching) == 0 {
		return nil
	}

	sort.Slice(matching, func(i, j int) bool {
		if matching[i].Priority != matching[j].Priority {
			return matching[i].Priority > matching[j].Priority
		}
		// Prefer season-specific profile over 'all' at equal priority.
		if (matching[i].Season != SeasonAll) != (matching[j].Season != SeasonAll) {
			return matching[i].Season != SeasonAll
		}
		return matching[i].Name < matching[j].Name
	})
	chosen := matching[0]
	return &chosen
}

// IsInQuietHours reports whether nowLocal falls within the profile's quiet hours (FR-042).
func IsInQuietHours(profile *ComfortProfile, nowLocal time.Time) bool {
	if profile == nil || profile.QuietStartLocal == nil || profile.QuietEndLocal == nil {
		return false
	}
	start := strings.TrimSpace(*profile.QuietStartLocal)
	end := strings.TrimSpace(*profile.QuietEndLocal)
	if start == "" || end == "" {
		return false
	}
	nowMin := nowLocal.Hour()*60 + nowLocal.Minute()
	return inLocalWindow(nowMin, start, end)
}

// EvaluateComfort computes explainable, multi-state comfort evaluations strictly
// from available, valid sensor readings—never fabricating CO2 or humidity status (FR-018, FR-019).
func EvaluateComfort(readings []MetricReadingView, profile *ComfortProfile, zone ZoneType) *ComfortEvaluation {
	if zone != ZoneIndoor {
		return nil
	}
	eff := DefaultBaselineProfile()
	var profileID *uuid.UUID
	if profile != nil {
		eff = *profile
		id := profile.ID
		profileID = &id
	}

	eval := &ComfortEvaluation{
		ActiveProfileID:   profileID,
		ActiveProfileName: eff.Name,
		TargetTempMinC:    eff.TempMinC,
		TargetTempMaxC:    eff.TempMaxC,
		SubStates:         make([]ComfortSubState, 0, 3),
		EvidenceType:      EvidenceDerived,
	}

	// 1. Mandatory temperature evaluation
	temp, hasTemp := findReading(readings, MetricTemperature)
	if !hasTemp || temp.QualityStatus != QualityOK {
		eval.SubStates = append(eval.SubStates, ComfortSubState{
			MetricType:   MetricTemperature,
			State:        ComfortUnavailable,
			Explanation:  "No valid current temperature reading available.",
			EvidenceType: EvidenceDerived,
		})
	} else {
		switch {
		case temp.Value > eff.TempMaxC:
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricTemperature,
				State:        ComfortTooWarm,
				Explanation:  fmt.Sprintf("%.1f °C is above target range (%.1f–%.1f °C for %s).", temp.Value, eff.TempMinC, eff.TempMaxC, eff.Name),
				EvidenceType: EvidenceDerived,
			})
		case temp.Value < eff.TempMinC:
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricTemperature,
				State:        ComfortTooCold,
				Explanation:  fmt.Sprintf("%.1f °C is below target range (%.1f–%.1f °C for %s).", temp.Value, eff.TempMinC, eff.TempMaxC, eff.Name),
				EvidenceType: EvidenceDerived,
			})
		default:
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricTemperature,
				State:        ComfortOptimal,
				Explanation:  fmt.Sprintf("%.1f °C is within target range (%.1f–%.1f °C for %s).", temp.Value, eff.TempMinC, eff.TempMaxC, eff.Name),
				EvidenceType: EvidenceDerived,
			})
		}
	}

	// 2. Optional relative humidity evaluation (ONLY if humidity sensor is present)
	if rh, hasRH := findReading(readings, MetricRelativeHumidity); hasRH && rh.QualityStatus == QualityOK {
		minRH := 35.0
		maxRH := 60.0
		if eff.HumidityMinPct != nil {
			minRH = *eff.HumidityMinPct
		}
		if eff.HumidityMaxPct != nil {
			maxRH = *eff.HumidityMaxPct
		}
		switch {
		case rh.Value > maxRH:
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricRelativeHumidity,
				State:        ComfortTooHumid,
				Explanation:  fmt.Sprintf("Relative humidity %.0f%% exceeds target max %.0f%%.", rh.Value, maxRH),
				EvidenceType: EvidenceDerived,
			})
		case rh.Value < minRH:
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricRelativeHumidity,
				State:        ComfortTooDry,
				Explanation:  fmt.Sprintf("Relative humidity %.0f%% is below target min %.0f%%.", rh.Value, minRH),
				EvidenceType: EvidenceDerived,
			})
		default:
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricRelativeHumidity,
				State:        ComfortOptimal,
				Explanation:  fmt.Sprintf("Relative humidity %.0f%% is within %.0f–%.0f%%.", rh.Value, minRH, maxRH),
				EvidenceType: EvidenceDerived,
			})
		}
	}

	// 3. Optional CO2 evaluation (ONLY if CO2 sensor is present)
	if co2, hasCO2 := findReading(readings, MetricCO2); hasCO2 && co2.QualityStatus == QualityOK {
		maxCO2 := 1000.0
		if eff.CO2MaxPPM != nil {
			maxCO2 = *eff.CO2MaxPPM
		}
		if co2.Value > maxCO2 {
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricCO2,
				State:        ComfortPoorAirQuality,
				Explanation:  fmt.Sprintf("CO₂ %.0f ppm exceeds target limit %.0f ppm.", co2.Value, maxCO2),
				EvidenceType: EvidenceDerived,
			})
		} else {
			eval.SubStates = append(eval.SubStates, ComfortSubState{
				MetricType:   MetricCO2,
				State:        ComfortOptimal,
				Explanation:  fmt.Sprintf("CO₂ %.0f ppm is within limit (<= %.0f ppm).", co2.Value, maxCO2),
				EvidenceType: EvidenceDerived,
			})
		}
	}

	return eval
}

// IsValidHHMM validates 24-hour local wall-clock strings ("00:00".."23:59").
func IsValidHHMM(raw string) bool {
	_, ok := parseHHMM(raw)
	return ok
}

// IsValidDaysOfWeek validates a comma-separated list of weekday tokens (mon..sun).
func IsValidDaysOfWeek(raw string) bool {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(raw)), ",")
	if len(parts) == 0 || len(parts) > 7 {
		return false
	}
	valid := map[string]bool{
		"mon": true, "tue": true, "wed": true, "thu": true, "fri": true, "sat": true, "sun": true,
	}
	for _, p := range parts {
		if !valid[strings.TrimSpace(p)] {
			return false
		}
	}
	return true
}

func matchesDay(daysCSV, dayToken string) bool {
	if strings.TrimSpace(daysCSV) == "" {
		return true
	}
	for _, part := range strings.Split(strings.ToLower(daysCSV), ",") {
		if strings.TrimSpace(part) == dayToken {
			return true
		}
	}
	return false
}

func inLocalWindow(nowMin int, startHHMM, endHHMM string) bool {
	s, okS := parseHHMM(startHHMM)
	e, okE := parseHHMM(endHHMM)
	if !okS || !okE {
		// Fail closed so malformed schedules or quiet hours never silently match 24/7.
		return false
	}
	if s <= e {
		return nowMin >= s && nowMin <= e
	}
	// Overnight window (e.g. 22:00 -> 07:00)
	return nowMin >= s || nowMin <= e
}

func parseHHMM(raw string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}
