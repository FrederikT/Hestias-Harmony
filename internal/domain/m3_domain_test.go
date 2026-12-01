package domain

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPsychrometrics_AbsoluteHumidityAndDewPoint(t *testing.T) {
	// Standard physical reference: 20 °C at 50% RH -> ~8.65 g/m³, dew point ~9.26 °C.
	ahIndoor := AbsoluteHumidityGm3(20.0, 50.0)
	if math.Abs(ahIndoor-8.65) > 0.15 {
		t.Fatalf("expected indoor AH ~8.65 g/m³, got %.2f", ahIndoor)
	}
	dp := DewPointC(20.0, 50.0)
	if math.Abs(dp-9.26) > 0.25 {
		t.Fatalf("expected dew point ~9.26 °C, got %.2f", dp)
	}

	// FR-025 critical case: winter outdoor 5 °C at 85% RH has HIGHER relative humidity than
	// indoor 20 °C at 50% RH, yet LOWER absolute humidity (~5.78 vs ~8.65 g/m³) -> beneficial!
	res := EvaluateDehumidification(20.0, 50.0, 5.0, 85.0, 0.8)
	if !res.Beneficial {
		t.Fatalf("expected cold 85%% RH outdoor air to dehumidify warm 50%% RH room, got %+v", res)
	}
	if res.DeltaGm3 < 2.5 {
		t.Fatalf("expected delta > 2.5 g/m³, got %.2f", res.DeltaGm3)
	}

	// Summer muggy outdoor 26 °C at 65% RH (~15.8 g/m³) vs indoor 22 °C at 55% RH (~10.7 g/m³) -> NOT beneficial!
	resSummer := EvaluateDehumidification(22.0, 55.0, 26.0, 65.0, 0.8)
	if resSummer.Beneficial {
		t.Fatalf("expected humid summer outdoor air NOT to dehumidify, got %+v", resSummer)
	}
}

func TestUC02_DifferentRoomProfilesSameTemperature(t *testing.T) {
	now := time.Date(2026, 7, 15, 23, 0, 0, 0, time.UTC) // Summer night 23:00
	readings := []MetricReadingView{
		{MetricType: MetricTemperature, Value: 20.0, Unit: "°C", QualityStatus: QualityOK, EvidenceType: EvidenceMeasured},
	}

	bedroomNight := ComfortProfile{
		ID: uuid.New(), Name: "Bedroom Night", Season: SeasonAll,
		DaysOfWeek: "mon,tue,wed,thu,fri,sat,sun", StartTimeLocal: "22:00", EndTimeLocal: "07:00",
		Priority: 20, TempMinC: 16.0, TempMaxC: 19.0, Enabled: true,
	}
	studyDay := ComfortProfile{
		ID: uuid.New(), Name: "Study Default", Season: SeasonAll,
		DaysOfWeek: "mon,tue,wed,thu,fri,sat,sun", StartTimeLocal: "00:00", EndTimeLocal: "23:59",
		Priority: 10, TempMinC: 20.0, TempMaxC: 23.0, Enabled: true,
	}

	activeBed := SelectActiveProfile([]ComfortProfile{bedroomNight}, now)
	if activeBed == nil || activeBed.Name != "Bedroom Night" {
		t.Fatalf("expected overnight Bedroom Night profile at 23:00, got %+v", activeBed)
	}

	bedEval := EvaluateComfort(readings, activeBed, ZoneIndoor)
	studyEval := EvaluateComfort(readings, &studyDay, ZoneIndoor)

	if len(bedEval.SubStates) != 1 || bedEval.SubStates[0].State != ComfortTooWarm {
		t.Fatalf("expected bedroom 20°C -> too_warm (temp-only), got %+v", bedEval.SubStates)
	}
	if len(studyEval.SubStates) != 1 || studyEval.SubStates[0].State != ComfortOptimal {
		t.Fatalf("expected study 20°C -> optimal (temp-only), got %+v", studyEval.SubStates)
	}
}

func TestUC03_ActiveVentilationSessionGoalAchieved(t *testing.T) {
	startT := 25.2
	targetT := 22.0
	session := &VentilationSession{
		ID:           uuid.New(),
		Goal:         "cooling",
		Source:       "manual",
		StartedAtUTC: time.Now().UTC().Add(-15 * time.Minute),
		StartTempC:   &startT,
		TargetTempC:  &targetT,
	}
	inReadings := []MetricReadingView{
		{MetricType: MetricTemperature, Value: 21.8, Unit: "°C", QualityStatus: QualityOK, EvidenceType: EvidenceMeasured},
	}
	outReadings := []MetricReadingView{
		{MetricType: MetricTemperature, Value: 17.5, Unit: "°C", QualityStatus: QualityOK, EvidenceType: EvidenceMeasured},
	}

	rec := EvaluateVentilation(ZoneIndoor, inReadings, outReadings, nil, session)
	if rec == nil || rec.Action != ActionStopVentilation {
		t.Fatalf("expected stop_ventilation when target reached, got %+v", rec)
	}
	if !strings.Contains(rec.Reasons[0], "window state is not sensor-verified") {
		t.Fatalf("expected epistemic disclaimer in stop reason, got %q", rec.Reasons[0])
	}

	// Outdoor zone must never receive ventilation recommendations.
	if outRec := EvaluateVentilation(ZoneOutdoor, inReadings, outReadings, nil, nil); outRec != nil {
		t.Fatalf("expected nil recommendation for outdoor zone, got %+v", outRec)
	}
}
