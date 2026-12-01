package domain

import (
	"time"

	"github.com/google/uuid"
)

// ZoneType classifies measurement points so outdoor/sheltered outdoor values
// never leak into indoor aggregates or indoor ventilation rules (FR-002, FR-003).
type ZoneType string

const (
	ZoneIndoor           ZoneType = "indoor"
	ZoneShelteredOutdoor ZoneType = "sheltered_outdoor"
	ZoneOutdoor          ZoneType = "outdoor"
)

// IsValid reports whether z is a supported spatial zone type.
func (z ZoneType) IsValid() bool {
	return z == ZoneIndoor || z == ZoneShelteredOutdoor || z == ZoneOutdoor
}

// EvidenceType enforces epistemic clarity between raw measurements,
// calculations, estimates, and forecasts (Section 1, Section 5).
type EvidenceType string

const (
	EvidenceMeasured  EvidenceType = "measured"
	EvidenceDerived   EvidenceType = "derived"
	EvidenceEstimated EvidenceType = "estimated"
	EvidenceForecast  EvidenceType = "forecast"
)

// QualityStatus marks observation plausibility and freshness (FR-010).
type QualityStatus string

const (
	QualityOK             QualityStatus = "ok"
	QualityOutOfRange     QualityStatus = "out_of_range"
	QualitySpike          QualityStatus = "spike"
	QualityStale          QualityStatus = "stale"
	QualitySensorConflict QualityStatus = "sensor_conflict"
)

// MetricType identifies a climate measurement quantity.
// Temperature is the sole mandatory metric (FR-005, FR-006).
type MetricType string

const (
	MetricTemperature      MetricType = "temperature"
	MetricRelativeHumidity MetricType = "relative_humidity"
	MetricCO2              MetricType = "co2"
	MetricAirQuality       MetricType = "air_quality"
	MetricVOC              MetricType = "voc"
)

// SpaceStatus represents current sensor freshness for a space.
type SpaceStatus string

const (
	SpaceStatusOnline  SpaceStatus = "online"
	SpaceStatusStale   SpaceStatus = "stale"
	SpaceStatusOffline SpaceStatus = "offline"
	SpaceStatusNoData  SpaceStatus = "no_data"
)

// Space represents a logical room or outdoor measurement location (FR-001).
type Space struct {
	ID                      uuid.UUID  `json:"id"`
	Name                    string     `json:"name"`
	ZoneType                ZoneType   `json:"zoneType"`
	GroupName               *string    `json:"groupName,omitempty"`
	OutdoorReferenceSpaceID *uuid.UUID `json:"outdoorReferenceSpaceId,omitempty"`
	CreatedAtUTC            time.Time  `json:"createdAtUtc"`
	UpdatedAtUTC            time.Time  `json:"updatedAtUtc"`
}

// Sensor represents a physical or synthetic sensor bound to a space (FR-007, FR-008).
type Sensor struct {
	ID                       uuid.UUID  `json:"id"`
	SpaceID                  *uuid.UUID `json:"spaceId,omitempty"`
	SourceSystem             string     `json:"sourceSystem"`
	ExternalDeviceID         string     `json:"externalDeviceId"`
	DisplayName              string     `json:"displayName"`
	BatteryPercent           *float64   `json:"batteryPercent,omitempty"`
	Availability             string     `json:"availability"`
	LastSeenAtUTC            *time.Time `json:"lastSeenAtUtc,omitempty"`
	SentinelForwardEnabled   bool       `json:"sentinelForwardEnabled"`
	SentinelExternalDeviceID *string    `json:"sentinelExternalDeviceId,omitempty"`
	CreatedAtUTC             time.Time  `json:"createdAtUtc"`
}

// SensorCalibration records versioned offset provenance (FR-009).
type SensorCalibration struct {
	ID              uuid.UUID  `json:"id"`
	SensorID        uuid.UUID  `json:"sensorId"`
	MetricType      MetricType `json:"metricType"`
	OffsetValue     float64    `json:"offsetValue"`
	Reason          string     `json:"reason"`
	ValidFromUTC    time.Time  `json:"validFromUtc"`
	CreatedByUserID *uuid.UUID `json:"createdByUserId,omitempty"`
}

// Observation is an immutable time-series reading with raw and calibrated values.
type Observation struct {
	ID                uuid.UUID     `json:"id"`
	SensorID          uuid.UUID     `json:"sensorId"`
	SpaceID           *uuid.UUID    `json:"spaceId,omitempty"`
	CollectorID       *uuid.UUID    `json:"collectorId,omitempty"`
	ExternalReadingID *string       `json:"externalReadingId,omitempty"`
	MetricType        MetricType    `json:"metricType"`
	RawValue          float64       `json:"rawValue"`
	CorrectedValue    float64       `json:"correctedValue"`
	Unit              string        `json:"unit"`
	CalibrationID     *uuid.UUID    `json:"calibrationId,omitempty"`
	QualityStatus     QualityStatus `json:"qualityStatus"`
	EvidenceType      EvidenceType  `json:"evidenceType"`
	ObservedAtUTC     time.Time     `json:"observedAtUtc"`
	IngestedAtUTC     time.Time     `json:"ingestedAtUtc"`
}

// MetricReadingView is the API representation of the latest reading for one metric.
type MetricReadingView struct {
	MetricType    MetricType    `json:"metricType"`
	Value         float64       `json:"value"`
	RawValue      float64       `json:"rawValue"`
	Unit          string        `json:"unit"`
	ObservedAtUTC time.Time     `json:"observedAtUtc"`
	EvidenceType  EvidenceType  `json:"evidenceType"`
	QualityStatus QualityStatus `json:"qualityStatus"`
}

// SpaceOverview summarizes a space, its dynamically discovered capabilities,
// latest readings, and temperature-only advisory when applicable.
type SpaceOverview struct {
	ID                         uuid.UUID           `json:"id"`
	Name                       string              `json:"name"`
	ZoneType                   ZoneType            `json:"zoneType"`
	GroupName                  *string             `json:"groupName,omitempty"`
	OutdoorReferenceSpaceID    *uuid.UUID          `json:"outdoorReferenceSpaceId,omitempty"`
	Capabilities               []MetricType        `json:"capabilities"`
	Status                     SpaceStatus         `json:"status"`
	LatestReadings             []MetricReadingView `json:"latestReadings"`
	TemperatureDeltaVsOutdoorC *float64                   `json:"temperatureDeltaVsOutdoorC,omitempty"`
	AdvisorySummary            *string                    `json:"advisorySummary,omitempty"`
	AdvisoryEvidenceType       *EvidenceType              `json:"advisoryEvidenceType,omitempty"`
	Comfort                    *ComfortEvaluation         `json:"comfort,omitempty"`
	Ventilation                *VentilationRecommendation `json:"ventilation,omitempty"`
	ActiveSession              *VentilationSession        `json:"activeSession,omitempty"`
}

// IndoorSummary aggregates exclusively indoor spaces (FR-003).
type IndoorSummary struct {
	IncludedSpaceCount  int          `json:"includedSpaceCount"`
	AverageTemperatureC *float64     `json:"averageTemperatureC,omitempty"`
	MinTemperatureC     *float64     `json:"minTemperatureC,omitempty"`
	MaxTemperatureC     *float64     `json:"maxTemperatureC,omitempty"`
	EvidenceType        EvidenceType `json:"evidenceType"`
	DataIncomplete      bool         `json:"dataIncomplete"`
}

// HouseOverview is returned by GET /api/v1/overview.
type HouseOverview struct {
	GeneratedAtUTC    time.Time       `json:"generatedAtUtc"`
	SyntheticDemoMode bool            `json:"syntheticDemoMode"`
	IndoorSummary     IndoorSummary   `json:"indoorSummary"`
	Spaces            []SpaceOverview `json:"spaces"`
}

// TimeSeriesPoint represents a single historical point.
type TimeSeriesPoint struct {
	ObservedAtUTC time.Time     `json:"observedAtUtc"`
	Value         float64       `json:"value"`
	RawValue      float64       `json:"rawValue"`
	QualityStatus QualityStatus `json:"qualityStatus"`
}

// HistoryStats summarizes a time range with time-weighted average and gap awareness.
type HistoryStats struct {
	Min             *float64 `json:"min,omitempty"`
	Max             *float64 `json:"max,omitempty"`
	TimeWeightedAvg *float64 `json:"timeWeightedAvg,omitempty"`
	SampleCount     int      `json:"sampleCount"`
	DataIncomplete  bool     `json:"dataIncomplete"`
}

// HistorySeries contains time-series data and stats for one space.
type HistorySeries struct {
	SpaceID   uuid.UUID         `json:"spaceId"`
	SpaceName string            `json:"spaceName"`
	ZoneType  ZoneType          `json:"zoneType"`
	Unit      string            `json:"unit"`
	Points    []TimeSeriesPoint `json:"points"`
	Stats     HistoryStats      `json:"stats"`
}

// HistoryResponse is returned by GET /api/v1/history.
type HistoryResponse struct {
	Metric  MetricType      `json:"metric"`
	FromUTC time.Time       `json:"fromUtc"`
	ToUTC   time.Time       `json:"toUtc"`
	Series  []HistorySeries `json:"series"`
}

// DashboardWidget defines one configurable widget block on a user/device dashboard (FR-012).
type DashboardWidget struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"` // indoor_summary | spaces_grid | history_comparison | sensor_health
	Title    string   `json:"title"`
	SpaceIDs []string `json:"spaceIds,omitempty"`
	Range    string   `json:"range,omitempty"`
}

// Dashboard stores a named collection of configurable widgets (FR-012, FR-013).
type Dashboard struct {
	ID           uuid.UUID         `json:"id"`
	Name         string            `json:"name"`
	IsDefault    bool              `json:"isDefault"`
	Widgets      []DashboardWidget `json:"widgets"`
	CreatedAtUTC time.Time         `json:"createdAtUtc"`
	UpdatedAtUTC time.Time         `json:"updatedAtUtc"`
}
