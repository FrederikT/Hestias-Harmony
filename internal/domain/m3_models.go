package domain

import (
	"time"

	"github.com/google/uuid"
)

type Season string

const (
	SeasonAll        Season = "all"
	SeasonSummer     Season = "summer"
	SeasonWinter     Season = "winter"
	SeasonTransition Season = "transition"
)

type ComfortProfile struct {
	ID                       uuid.UUID `json:"id"`
	SpaceID                  uuid.UUID `json:"spaceId"`
	Name                     string    `json:"name"`
	Season                   Season    `json:"season"`
	DaysOfWeek               string    `json:"daysOfWeek"` // comma-separated: mon,tue,wed,thu,fri,sat,sun
	StartTimeLocal           string    `json:"startTimeLocal"`
	EndTimeLocal             string    `json:"endTimeLocal"`
	Priority                 int       `json:"priority"`
	TempMinC                 float64   `json:"tempMinC"`
	TempMaxC                 float64   `json:"tempMaxC"`
	HumidityMinPct           *float64  `json:"humidityMinPct,omitempty"`
	HumidityMaxPct           *float64  `json:"humidityMaxPct,omitempty"`
	CO2MaxPPM                *float64  `json:"co2MaxPpm,omitempty"`
	HysteresisTempC          float64   `json:"hysteresisTempC"`
	HysteresisAbsHumidityGm3 float64   `json:"hysteresisAbsHumidityGm3"`
	QuietStartLocal          *string   `json:"quietStartLocal,omitempty"`
	QuietEndLocal            *string   `json:"quietEndLocal,omitempty"`
	Enabled                  bool      `json:"enabled"`
	CreatedAtUTC             time.Time `json:"createdAtUtc"`
	UpdatedAtUTC             time.Time `json:"updatedAtUtc"`
}

type ComfortState string

const (
	ComfortOptimal        ComfortState = "optimal"
	ComfortTooWarm        ComfortState = "too_warm"
	ComfortTooCold        ComfortState = "too_cold"
	ComfortTooHumid       ComfortState = "too_humid"
	ComfortTooDry         ComfortState = "too_dry"
	ComfortPoorAirQuality ComfortState = "poor_air_quality"
	ComfortUnavailable    ComfortState = "unavailable"
)

type ComfortSubState struct {
	MetricType   MetricType   `json:"metricType"`
	State        ComfortState `json:"state"`
	Explanation  string       `json:"explanation"`
	EvidenceType EvidenceType `json:"evidenceType"`
}

type ComfortEvaluation struct {
	ActiveProfileID   *uuid.UUID        `json:"activeProfileId,omitempty"`
	ActiveProfileName string            `json:"activeProfileName"`
	TargetTempMinC    float64           `json:"targetTempMinC"`
	TargetTempMaxC    float64           `json:"targetTempMaxC"`
	SubStates         []ComfortSubState `json:"subStates"`
	EvidenceType      EvidenceType      `json:"evidenceType"`
}

type DehumidificationResult struct {
	IndoorAbsHumidityGm3  float64 `json:"indoorAbsHumidityGm3"`
	OutdoorAbsHumidityGm3 float64 `json:"outdoorAbsHumidityGm3"`
	DeltaGm3              float64 `json:"deltaGm3"` // positive = indoor has more moisture than outdoor
	IndoorDewPointC       float64 `json:"indoorDewPointC"`
	OutdoorDewPointC      float64 `json:"outdoorDewPointC"`
	Beneficial            bool    `json:"beneficial"`
	Explanation           string  `json:"explanation"`
}

type VentilationAction string

const (
	ActionVentilateNow    VentilationAction = "ventilate_now"
	ActionAvoidVentilate  VentilationAction = "avoid_ventilation"
	ActionStopVentilation VentilationAction = "stop_ventilation"
	ActionMonitor         VentilationAction = "monitor"
)

type VentilationRecommendation struct {
	Action         VentilationAction       `json:"action"`
	Goals          []string                `json:"goals"`
	Priority       int                     `json:"priority"`
	Reasons        []string                `json:"reasons"`
	Conflicts      []string                `json:"conflicts,omitempty"`
	EvidenceType   EvidenceType            `json:"evidenceType"`
	Psychrometrics *DehumidificationResult `json:"psychrometrics,omitempty"`
}

type VentilationSession struct {
	ID                uuid.UUID    `json:"id"`
	SpaceID           uuid.UUID    `json:"spaceId"`
	Goal              string       `json:"goal"`   // cooling | air_exchange | dehumidification | air_quality
	Source            string       `json:"source"` // manual | estimated
	StartedAtUTC      time.Time    `json:"startedAtUtc"`
	EndedAtUTC        *time.Time   `json:"endedAtUtc,omitempty"`
	StartTempC        *float64     `json:"startTempC,omitempty"`
	EndTempC          *float64     `json:"endTempC,omitempty"`
	StartHumidityPct  *float64     `json:"startHumidityPct,omitempty"`
	EndHumidityPct    *float64     `json:"endHumidityPct,omitempty"`
	StartOutdoorTempC *float64     `json:"startOutdoorTempC,omitempty"`
	TargetTempC       *float64     `json:"targetTempC,omitempty"`
	GoalAchieved      *bool        `json:"goalAchieved,omitempty"`
	OutcomeSummary    string       `json:"outcomeSummary"`
	EvidenceType      EvidenceType `json:"evidenceType"`
	CreatedAtUTC      time.Time    `json:"createdAtUtc"`
}

type Notification struct {
	ID                uuid.UUID    `json:"id"`
	SpaceID           *uuid.UUID   `json:"spaceId,omitempty"`
	DedupKey          string       `json:"dedupKey"`
	Category          string       `json:"category"`
	Severity          string       `json:"severity"` // info | warning | urgent
	Title             string       `json:"title"`
	Body              string       `json:"body"`
	Reason            string       `json:"reason"`
	RecommendedAction string       `json:"recommendedAction"`
	EvidenceType      EvidenceType `json:"evidenceType"`
	ReadAtUTC         *time.Time   `json:"readAtUtc,omitempty"`
	CreatedAtUTC      time.Time    `json:"createdAtUtc"`
}

type PushSubscription struct {
	ID           uuid.UUID `json:"id"`
	UserID       uuid.UUID `json:"userId"`
	Endpoint     string    `json:"endpoint"`
	P256DHKey    string    `json:"p256dhKey"`
	AuthKey      string    `json:"authKey"`
	UserAgent    string    `json:"userAgent"`
	CreatedAtUTC time.Time `json:"createdAtUtc"`
}
