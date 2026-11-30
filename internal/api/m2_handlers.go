package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

func (s *Server) handleListSensors(w http.ResponseWriter, r *http.Request) {
	items, err := s.repo.ListSensors(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list sensors")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleUpdateSensor(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("sensorId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid sensorId")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		SpaceID     *uuid.UUID `json:"spaceId"`
		DisplayName string     `json:"displayName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if len(displayName) > maxMetaLen {
		writeError(w, http.StatusBadRequest, "displayName exceeds 128 characters")
		return
	}
	if req.SpaceID != nil {
		if _, err := s.repo.GetSpace(r.Context(), *req.SpaceID); errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "target spaceId does not exist")
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify target space")
			return
		}
	}

	updated, err := s.repo.UpdateSensorAssignment(r.Context(), id, req.SpaceID, displayName)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "sensor not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update sensor")
		return
	}
	s.auditInfo("sensor_updated", "sensorId", id.String())
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListCalibrations(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("sensorId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid sensorId")
		return
	}
	items, err := s.repo.ListCalibrations(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list calibrations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCalibration(w http.ResponseWriter, r *http.Request) {
	sensorID, err := uuid.Parse(r.PathValue("sensorId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid sensorId")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		MetricType   domain.MetricType `json:"metricType"`
		OffsetValue  float64           `json:"offsetValue"`
		Reason       string            `json:"reason"`
		ValidFromUTC *time.Time        `json:"validFromUtc"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	metricType := domain.MetricType(strings.TrimSpace(string(req.MetricType)))
	if metricType == "" {
		metricType = domain.MetricTemperature
	}
	switch metricType {
	case domain.MetricTemperature, domain.MetricRelativeHumidity, domain.MetricCO2, domain.MetricAirQuality, domain.MetricVOC:
	default:
		writeError(w, http.StatusBadRequest, "unsupported metricType")
		return
	}
	req.MetricType = metricType
	if math.IsNaN(req.OffsetValue) || math.IsInf(req.OffsetValue, 0) || req.OffsetValue < -20.0 || req.OffsetValue > 20.0 {
		writeError(w, http.StatusBadRequest, "offsetValue must be between -20 and +20")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 256 {
		writeError(w, http.StatusBadRequest, "reason exceeds 256 characters")
		return
	}
	validFrom := time.Now().UTC()
	if req.ValidFromUTC != nil && !req.ValidFromUTC.IsZero() {
		validFrom = req.ValidFromUTC.UTC()
	}

	var createdBy *uuid.UUID
	if p, ok := auth.PrincipalFromContext(r.Context()); ok && p.Type == "user" {
		uid := p.ID
		createdBy = &uid
	}

	cal := domain.SensorCalibration{
		ID:              uuid.New(),
		SensorID:        sensorID,
		MetricType:      req.MetricType,
		OffsetValue:     req.OffsetValue,
		Reason:          reason,
		ValidFromUTC:    validFrom,
		CreatedByUserID: createdBy,
	}
	if err := s.repo.CreateCalibration(r.Context(), cal); errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "sensor not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create calibration")
		return
	}
	s.auditInfo("calibration_created", "sensorId", sensorID.String(), "metric", string(cal.MetricType), "offset", cal.OffsetValue)
	writeJSON(w, http.StatusCreated, cal)
}

func (s *Server) handleListDashboards(w http.ResponseWriter, r *http.Request) {
	items, err := s.repo.ListDashboards(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list dashboards")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleSaveDashboard(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		ID        *uuid.UUID               `json:"id"`
		Name      string                   `json:"name"`
		IsDefault bool                     `json:"isDefault"`
		Widgets   []domain.DashboardWidget `json:"widgets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		writeError(w, http.StatusBadRequest, "dashboard name (1..80 chars) required")
		return
	}
	if len(req.Widgets) > 24 {
		writeError(w, http.StatusBadRequest, "at most 24 widgets per dashboard")
		return
	}
	for _, wgt := range req.Widgets {
		if strings.TrimSpace(wgt.ID) == "" || len(wgt.Title) > 80 {
			writeError(w, http.StatusBadRequest, "each widget requires a non-empty id and title <= 80 chars")
			return
		}
		switch wgt.Type {
		case "indoor_summary", "spaces_grid", "history_comparison", "sensor_health":
		default:
			writeError(w, http.StatusBadRequest, "unsupported widget type")
			return
		}
	}
	now := time.Now().UTC()
	id := uuid.New()
	if req.ID != nil && *req.ID != uuid.Nil {
		id = *req.ID
	}
	if req.Widgets == nil {
		req.Widgets = []domain.DashboardWidget{}
	}
	dash := domain.Dashboard{
		ID:           id,
		Name:         name,
		IsDefault:    req.IsDefault,
		Widgets:      req.Widgets,
		CreatedAtUTC: now,
		UpdatedAtUTC: now,
	}
	if err := s.repo.UpsertDashboard(r.Context(), dash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save dashboard")
		return
	}
	writeJSON(w, http.StatusCreated, dash)
}

func (s *Server) handleDeleteDashboard(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("dashboardId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid dashboardId")
		return
	}
	if err := s.repo.DeleteDashboard(r.Context(), id); errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "dashboard not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete dashboard")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleExportCSV streams RFC 4180 CSV observations with formula-injection sanitization (FR-034).
func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rawIDs := strings.TrimSpace(q.Get("spaceIds"))
	if rawIDs == "" {
		writeError(w, http.StatusBadRequest, "spaceIds query parameter is required")
		return
	}
	metric := domain.MetricType(strings.TrimSpace(q.Get("metric")))
	if metric == "" {
		metric = domain.MetricTemperature
	}
	fromUTC, toUTC, err := resolveTimeRange(q.Get("range"), q.Get("from"), q.Get("to"), time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	parts := strings.Split(rawIDs, ",")
	if len(parts) > 20 {
		writeError(w, http.StatusBadRequest, "at most 20 spaceIds allowed")
		return
	}

	// Validate & deduplicate all spaceIds before writing HTTP 200 headers.
	seen := make(map[uuid.UUID]struct{}, len(parts))
	spaceIDs := make([]uuid.UUID, 0, len(parts))
	for _, rawID := range parts {
		id, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid spaceId in spaceIds")
			return
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		spaceIDs = append(spaceIDs, id)
	}

	queryCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="hestia-climate-export.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"space_name", "zone_type", "metric_type", "observed_at_utc",
		"raw_value", "corrected_value", "unit", "quality_status", "evidence_type",
	})

	for _, id := range spaceIDs {
		if queryCtx.Err() != nil {
			break
		}
		sp, err := s.repo.GetSpace(queryCtx, id)
		if err != nil {
			continue
		}
		obs, err := s.repo.GetHistory(queryCtx, id, metric, fromUTC, toUTC)
		if err != nil {
			s.auditWarn("csv_export_history_error", "spaceId", id.String(), "err", err.Error())
			break
		}
		for _, o := range obs {
			if err := cw.Write([]string{
				sanitizeCSVCell(sp.Name),
				string(sp.ZoneType),
				sanitizeCSVCell(string(o.MetricType)),
				o.ObservedAtUTC.UTC().Format(time.RFC3339),
				strconv.FormatFloat(o.RawValue, 'f', 3, 64),
				strconv.FormatFloat(o.CorrectedValue, 'f', 3, 64),
				sanitizeCSVCell(o.Unit),
				string(o.QualityStatus),
				string(o.EvidenceType),
			}); err != nil {
				break
			}
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		s.auditWarn("csv_export_flush_error", "err", fmt.Sprintf("%v", err))
	}
}

// sanitizeCSVCell neutralizes spreadsheet formula injection (=, +, -, @, tab, CR, LF)
// including leading-whitespace obfuscation.
func sanitizeCSVCell(v string) string {
	trimmed := strings.TrimLeft(v, " \t\r\n")
	if trimmed == "" {
		return v
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + v
	default:
		if v[0] == '\t' || v[0] == '\r' || v[0] == '\n' {
			return "'" + v
		}
		return v
	}
}
