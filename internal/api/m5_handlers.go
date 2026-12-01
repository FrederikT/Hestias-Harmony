package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/reports"
)

func (s *Server) handleListMonthlyReports(w http.ResponseWriter, r *http.Request) {
	items, err := s.repo.ListMonthlyReports(r.Context(), 24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list monthly reports")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGenerateMonthlyReport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Year  int `json:"year"`
		Month int `json:"month"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if (req.Year == 0) != (req.Month == 0) {
		writeError(w, http.StatusBadRequest, "provide both year and month, or omit both to generate previous month")
		return
	}

	loc := s.cfg.Location
	if loc == nil {
		loc = time.UTC
	}
	nowLocal := time.Now().In(loc)
	if req.Year == 0 && req.Month == 0 {
		prev := time.Date(nowLocal.Year(), nowLocal.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
		req.Year = prev.Year()
		req.Month = int(prev.Month())
	}
	if req.Year < 2000 || req.Year > 2200 || req.Month < 1 || req.Month > 12 {
		writeError(w, http.StatusBadRequest, "valid year (2000..2200) and month (1..12) required")
		return
	}

	svc := reports.NewService(s.repo, s.cfg.StaleThreshold)
	rep, err := svc.GenerateMonthlyReport(r.Context(), req.Year, req.Month, loc, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate monthly report")
		return
	}
	s.auditInfo("monthly_report_generated", "year", req.Year, "month", req.Month)
	writeJSON(w, http.StatusCreated, rep)
}

func (s *Server) handleGetRetentionSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.repo.GetRetentionSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load retention settings")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUpdateRetentionSettings(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		RawRetentionDays    int `json:"rawRetentionDays"`
		RollupRetentionDays int `json:"rollupRetentionDays"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.RawRetentionDays < 30 || req.RawRetentionDays > 36500 {
		writeError(w, http.StatusBadRequest, "rawRetentionDays must be between 30 and 36500")
		return
	}
	if req.RollupRetentionDays < 365 || req.RollupRetentionDays > 36500 || req.RollupRetentionDays < req.RawRetentionDays {
		writeError(w, http.StatusBadRequest, "rollupRetentionDays must be >= rawRetentionDays and between 365 and 36500")
		return
	}
	updated := domain.RetentionSettings{
		RawRetentionDays:    req.RawRetentionDays,
		RollupRetentionDays: req.RollupRetentionDays,
		UpdatedAtUTC:        time.Now().UTC(),
	}
	if err := s.repo.UpdateRetentionSettings(r.Context(), updated); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update retention settings")
		return
	}
	s.auditInfo("retention_settings_updated", "rawDays", updated.RawRetentionDays, "rollupDays", updated.RollupRetentionDays)
	writeJSON(w, http.StatusOK, updated)
}
