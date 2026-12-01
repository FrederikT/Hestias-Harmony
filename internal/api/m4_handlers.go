package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/analytics"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
	"github.com/hestias-harmony/hestias-harmony/internal/weather"
)

func (s *Server) handleGetWeather(w http.ResponseWriter, r *http.Request) {
	if s.weatherSvc == nil {
		writeJSON(w, http.StatusOK, weather.ForecastSnapshot{
			Provider:      "none",
			Status:        weather.StatusUnconfigured,
			Hourly:        []weather.HourlyPoint{},
			StatusMessage: "External weather provider is not configured; local sensors remain active.",
		})
		return
	}
	snap := s.weatherSvc.GetForecast(r.Context())
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleSpaceAnalytics(w http.ResponseWriter, r *http.Request) {
	spaceID, err := uuid.Parse(r.PathValue("spaceId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid spaceId")
		return
	}
	sp, err := s.repo.GetSpace(r.Context(), spaceID)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load space")
		return
	}

	now := time.Now().UTC()
	from := now.Add(-7 * 24 * time.Hour)
	obs, err := s.repo.GetHistory(r.Context(), sp.ID, domain.MetricTemperature, from, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load temperature history")
		return
	}
	points := make([]domain.TimeSeriesPoint, 0, len(obs))
	for _, o := range obs {
		points = append(points, domain.TimeSeriesPoint{
			ObservedAtUTC: o.ObservedAtUTC.UTC(),
			Value:         o.CorrectedValue,
			RawValue:      o.RawValue,
			QualityStatus: o.QualityStatus,
		})
	}

	var outTemp *float64
	if sp.OutdoorReferenceSpaceID != nil {
		outObs, err := s.repo.GetLatestObservationsBySpace(r.Context(), *sp.OutdoorReferenceSpaceID)
		if err == nil {
			for _, o := range outObs {
				if o.MetricType == domain.MetricTemperature && o.QualityStatus == domain.QualityOK && now.Sub(o.ObservedAtUTC) <= s.cfg.StaleThreshold {
					v := o.CorrectedValue
					outTemp = &v
				}
			}
		}
	}

	profiles, _ := s.repo.ListComfortProfiles(r.Context(), &sp.ID)
	nowLocal := now
	if s.cfg.Location != nil {
		nowLocal = now.In(s.cfg.Location)
	}
	activeProfile := domain.SelectActiveProfile(profiles, nowLocal)

	var weatherSnap weather.ForecastSnapshot
	if s.weatherSvc != nil {
		weatherSnap = s.weatherSvc.GetForecast(r.Context())
	} else {
		weatherSnap = weather.ForecastSnapshot{Status: weather.StatusUnconfigured, Hourly: []weather.HourlyPoint{}}
	}

	result := analytics.AnalyzeSpace(sp.ZoneType, points, outTemp, activeProfile, weatherSnap, now)
	writeJSON(w, http.StatusOK, result)
}
