package domain

import (
	"time"

	"github.com/google/uuid"
)

type MonthlySpaceReport struct {
	SpaceID          uuid.UUID    `json:"spaceId"`
	SpaceName        string       `json:"spaceName"`
	ZoneType         ZoneType     `json:"zoneType"`
	MinTempC         *float64     `json:"minTempC,omitempty"`
	MaxTempC         *float64     `json:"maxTempC,omitempty"`
	TimeWeightedAvgC *float64     `json:"timeWeightedAvgC,omitempty"`
	SampleCount      int          `json:"sampleCount"`
	DataIncomplete   bool         `json:"dataIncomplete"`
	MissingMetrics   []MetricType `json:"missingMetrics"`
	SessionCount     int          `json:"sessionCount"`
	AchievedSessions int          `json:"achievedSessions"`
}

type MonthlyReportPayload struct {
	IndoorAverageTempC       *float64             `json:"indoorAverageTempC,omitempty"`
	IndoorMinTempC           *float64             `json:"indoorMinTempC,omitempty"`
	IndoorMaxTempC           *float64             `json:"indoorMaxTempC,omitempty"`
	PrevMonthIndoorAvgDeltaC *float64             `json:"prevMonthIndoorAvgDeltaC,omitempty"`
	TotalVentilationSessions int                  `json:"totalVentilationSessions"`
	Spaces                   []MonthlySpaceReport `json:"spaces"`
	EvidenceType             EvidenceType         `json:"evidenceType"`
	Notes                    []string             `json:"notes"`
}

type MonthlyReport struct {
	ID           uuid.UUID            `json:"id"`
	Year         int                  `json:"year"`
	Month        int                  `json:"month"`
	Timezone     string               `json:"timezone"`
	Payload      MonthlyReportPayload `json:"payload"`
	CreatedAtUTC time.Time            `json:"createdAtUtc"`
}

type RetentionSettings struct {
	RawRetentionDays    int       `json:"rawRetentionDays"`
	RollupRetentionDays int       `json:"rollupRetentionDays"`
	UpdatedAtUTC        time.Time `json:"updatedAtUtc"`
}
