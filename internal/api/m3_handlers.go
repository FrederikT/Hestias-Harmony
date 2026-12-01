package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := s.authenticateRequest(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if p.Type != "user" {
			writeError(w, http.StatusForbidden, "household user account required")
			return
		}
		next(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	}
}

func (s *Server) handleListComfortProfiles(w http.ResponseWriter, r *http.Request) {
	var spaceID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("spaceId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid spaceId")
			return
		}
		spaceID = &id
	}
	items, err := s.repo.ListComfortProfiles(r.Context(), spaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list comfort profiles")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleSaveComfortProfile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		ID                       *uuid.UUID    `json:"id"`
		SpaceID                  uuid.UUID     `json:"spaceId"`
		Name                     string        `json:"name"`
		Season                   domain.Season `json:"season"`
		DaysOfWeek               string        `json:"daysOfWeek"`
		StartTimeLocal           string        `json:"startTimeLocal"`
		EndTimeLocal             string        `json:"endTimeLocal"`
		Priority                 int           `json:"priority"`
		TempMinC                 float64       `json:"tempMinC"`
		TempMaxC                 float64       `json:"tempMaxC"`
		HumidityMinPct           *float64      `json:"humidityMinPct"`
		HumidityMaxPct           *float64      `json:"humidityMaxPct"`
		CO2MaxPPM                *float64      `json:"co2MaxPpm"`
		HysteresisTempC          float64       `json:"hysteresisTempC"`
		HysteresisAbsHumidityGm3 float64       `json:"hysteresisAbsHumidityGm3"`
		QuietStartLocal          *string       `json:"quietStartLocal"`
		QuietEndLocal            *string       `json:"quietEndLocal"`
		Enabled                  *bool         `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if req.SpaceID == uuid.Nil || name == "" || len(name) > 80 {
		writeError(w, http.StatusBadRequest, "valid spaceId and name (1..80 chars) required")
		return
	}
	if req.TempMaxC <= req.TempMinC || req.TempMinC < 5 || req.TempMaxC > 40 {
		writeError(w, http.StatusBadRequest, "tempMinC and tempMaxC must be within 5..40 °C with tempMaxC > tempMinC")
		return
	}
	sp, err := s.repo.GetSpace(r.Context(), req.SpaceID)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify space")
		return
	}
	if sp.ZoneType != domain.ZoneIndoor {
		writeError(w, http.StatusBadRequest, "comfort profiles apply to indoor spaces only")
		return
	}

	season := req.Season
	if season == "" {
		season = domain.SeasonAll
	}
	switch season {
	case domain.SeasonAll, domain.SeasonSummer, domain.SeasonWinter, domain.SeasonTransition:
	default:
		writeError(w, http.StatusBadRequest, "invalid season")
		return
	}

	days := strings.TrimSpace(req.DaysOfWeek)
	if days == "" {
		days = "mon,tue,wed,thu,fri,sat,sun"
	}
	if !domain.IsValidDaysOfWeek(days) {
		writeError(w, http.StatusBadRequest, "daysOfWeek must be a comma-separated list of mon..sun")
		return
	}
	startTime := strings.TrimSpace(req.StartTimeLocal)
	if startTime == "" {
		startTime = "00:00"
	}
	endTime := strings.TrimSpace(req.EndTimeLocal)
	if endTime == "" {
		endTime = "23:59"
	}
	if !domain.IsValidHHMM(startTime) || !domain.IsValidHHMM(endTime) {
		writeError(w, http.StatusBadRequest, "startTimeLocal and endTimeLocal must be valid HH:MM (00:00..23:59)")
		return
	}
	if (req.QuietStartLocal != nil && strings.TrimSpace(*req.QuietStartLocal) != "") != (req.QuietEndLocal != nil && strings.TrimSpace(*req.QuietEndLocal) != "") {
		writeError(w, http.StatusBadRequest, "quietStartLocal and quietEndLocal must be provided together")
		return
	}
	if req.QuietStartLocal != nil && strings.TrimSpace(*req.QuietStartLocal) != "" {
		qs := strings.TrimSpace(*req.QuietStartLocal)
		qe := strings.TrimSpace(*req.QuietEndLocal)
		if !domain.IsValidHHMM(qs) || !domain.IsValidHHMM(qe) {
			writeError(w, http.StatusBadRequest, "quietStartLocal and quietEndLocal must be valid HH:MM")
			return
		}
		req.QuietStartLocal = &qs
		req.QuietEndLocal = &qe
	}
	if req.HumidityMinPct != nil && (*req.HumidityMinPct < 0 || *req.HumidityMinPct > 100) {
		writeError(w, http.StatusBadRequest, "humidityMinPct must be within 0..100")
		return
	}
	if req.HumidityMaxPct != nil && (*req.HumidityMaxPct < 0 || *req.HumidityMaxPct > 100) {
		writeError(w, http.StatusBadRequest, "humidityMaxPct must be within 0..100")
		return
	}
	if req.HumidityMinPct != nil && req.HumidityMaxPct != nil && *req.HumidityMaxPct <= *req.HumidityMinPct {
		writeError(w, http.StatusBadRequest, "humidityMaxPct must be greater than humidityMinPct")
		return
	}
	if req.CO2MaxPPM != nil && (*req.CO2MaxPPM < 300 || *req.CO2MaxPPM > 5000) {
		writeError(w, http.StatusBadRequest, "co2MaxPpm must be within 300..5000")
		return
	}
	hystT := req.HysteresisTempC
	if hystT <= 0 {
		hystT = 0.4
	}
	if hystT > 5.0 {
		writeError(w, http.StatusBadRequest, "hysteresisTempC must be <= 5.0")
		return
	}
	hystAH := req.HysteresisAbsHumidityGm3
	if hystAH <= 0 {
		hystAH = 0.8
	}
	if hystAH > 10.0 {
		writeError(w, http.StatusBadRequest, "hysteresisAbsHumidityGm3 must be <= 10.0")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	id := uuid.New()
	if req.ID != nil && *req.ID != uuid.Nil {
		id = *req.ID
	}
	now := time.Now().UTC()
	profile := domain.ComfortProfile{
		ID:                       id,
		SpaceID:                  req.SpaceID,
		Name:                     name,
		Season:                   season,
		DaysOfWeek:               days,
		StartTimeLocal:           startTime,
		EndTimeLocal:             endTime,
		Priority:                 req.Priority,
		TempMinC:                 req.TempMinC,
		TempMaxC:                 req.TempMaxC,
		HumidityMinPct:           req.HumidityMinPct,
		HumidityMaxPct:           req.HumidityMaxPct,
		CO2MaxPPM:                req.CO2MaxPPM,
		HysteresisTempC:          hystT,
		HysteresisAbsHumidityGm3: hystAH,
		QuietStartLocal:          req.QuietStartLocal,
		QuietEndLocal:            req.QuietEndLocal,
		Enabled:                  enabled,
		CreatedAtUTC:             now,
		UpdatedAtUTC:             now,
	}
	if err := s.repo.UpsertComfortProfile(r.Context(), profile); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save comfort profile")
		return
	}
	s.auditInfo("comfort_profile_saved", "profileId", profile.ID.String(), "spaceId", profile.SpaceID.String())
	writeJSON(w, http.StatusCreated, profile)
}

func (s *Server) handleDeleteComfortProfile(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("profileId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid profileId")
		return
	}
	if err := s.repo.DeleteComfortProfile(r.Context(), id); errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "comfort profile not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete comfort profile")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	var spaceID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("spaceId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid spaceId")
			return
		}
		spaceID = &id
	}
	items, err := s.repo.ListVentilationSessions(r.Context(), spaceID, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list ventilation sessions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		SpaceID     uuid.UUID `json:"spaceId"`
		Goal        string    `json:"goal"`
		TargetTempC *float64  `json:"targetTempC"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	goal := strings.TrimSpace(req.Goal)
	if goal == "" {
		goal = "cooling"
	}
	switch goal {
	case "cooling", "air_exchange", "dehumidification", "air_quality":
	default:
		writeError(w, http.StatusBadRequest, "goal must be cooling, air_exchange, dehumidification, or air_quality")
		return
	}

	sp, err := s.repo.GetSpace(r.Context(), req.SpaceID)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch space")
		return
	}
	if sp.ZoneType != domain.ZoneIndoor {
		writeError(w, http.StatusBadRequest, "ventilation sessions can only be started for indoor spaces")
		return
	}

	now := time.Now().UTC()
	latest, _ := s.repo.GetLatestObservationsBySpace(r.Context(), sp.ID)
	var startTemp, startRH, startOutTemp *float64
	for _, o := range latest {
		if o.QualityStatus != domain.QualityOK || now.Sub(o.ObservedAtUTC) > s.cfg.StaleThreshold {
			continue
		}
		v := o.CorrectedValue
		if o.MetricType == domain.MetricTemperature {
			startTemp = &v
		} else if o.MetricType == domain.MetricRelativeHumidity {
			startRH = &v
		}
	}
	if sp.OutdoorReferenceSpaceID != nil {
		outObs, _ := s.repo.GetLatestObservationsBySpace(r.Context(), *sp.OutdoorReferenceSpaceID)
		for _, o := range outObs {
			if o.MetricType == domain.MetricTemperature && o.QualityStatus == domain.QualityOK && now.Sub(o.ObservedAtUTC) <= s.cfg.StaleThreshold {
				v := o.CorrectedValue
				startOutTemp = &v
			}
		}
	}

	targetTemp := req.TargetTempC
	if targetTemp != nil && (*targetTemp < 5.0 || *targetTemp > 40.0) {
		writeError(w, http.StatusBadRequest, "targetTempC must be within 5..40 °C")
		return
	}
	if targetTemp == nil && goal == "cooling" {
		profiles, _ := s.repo.ListComfortProfiles(r.Context(), &sp.ID)
		if active := domain.SelectActiveProfile(profiles, now.In(s.cfg.Location)); active != nil {
			t := active.TempMaxC
			targetTemp = &t
		} else {
			t := domain.DefaultBaselineProfile().TempMaxC
			targetTemp = &t
		}
	}

	session := domain.VentilationSession{
		ID:                uuid.New(),
		SpaceID:           sp.ID,
		Goal:              goal,
		Source:            "manual",
		StartedAtUTC:      now,
		StartTempC:        startTemp,
		StartHumidityPct:  startRH,
		StartOutdoorTempC: startOutTemp,
		TargetTempC:       targetTemp,
		EvidenceType:      domain.EvidenceMeasured,
		CreatedAtUTC:      now,
	}
	if err := s.repo.StartVentilationSession(r.Context(), session); errors.Is(err, storage.ErrConflict) {
		writeError(w, http.StatusConflict, "an active ventilation session is already running for this space")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start ventilation session")
		return
	}
	writeJSON(w, http.StatusCreated, session)
}

func (s *Server) handleStopSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("sessionId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid sessionId")
		return
	}
	session, err := s.repo.GetVentilationSession(r.Context(), id)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "session not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load session")
		return
	}
	if session.EndedAtUTC != nil {
		writeError(w, http.StatusConflict, "session is already ended")
		return
	}

	now := time.Now().UTC()
	session.EndedAtUTC = &now

	latest, _ := s.repo.GetLatestObservationsBySpace(r.Context(), session.SpaceID)
	for _, o := range latest {
		if o.QualityStatus != domain.QualityOK || now.Sub(o.ObservedAtUTC) > s.cfg.StaleThreshold {
			continue
		}
		v := o.CorrectedValue
		if o.MetricType == domain.MetricTemperature {
			session.EndTempC = &v
		} else if o.MetricType == domain.MetricRelativeHumidity {
			session.EndHumidityPct = &v
		}
	}

	durMin := int(now.Sub(session.StartedAtUTC).Minutes())
	if session.Goal == "cooling" && session.EndTempC != nil && session.TargetTempC != nil {
		achieved := *session.EndTempC <= *session.TargetTempC
		session.GoalAchieved = &achieved
		deltaStr := ""
		if session.StartTempC != nil {
			deltaStr = fmt.Sprintf(" (Δ %+.1f °C)", *session.EndTempC-*session.StartTempC)
		}
		if achieved {
			session.OutcomeSummary = fmt.Sprintf("Stopped after %d min: temperature target reached (%.1f °C <= %.1f °C)%s. Air exchange quality is not sensor-verified in temperature-only mode.", durMin, *session.EndTempC, *session.TargetTempC, deltaStr)
		} else {
			session.OutcomeSummary = fmt.Sprintf("Stopped after %d min: ended at %.1f °C%s (target %.1f °C).", durMin, *session.EndTempC, deltaStr, *session.TargetTempC)
		}
	} else {
		session.OutcomeSummary = fmt.Sprintf("Stopped %s session after %d min. Effect assessed only on available sensors.", session.Goal, durMin)
	}

	if err := s.repo.UpdateVentilationSession(r.Context(), session); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to stop ventilation session")
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	items, err := s.repo.ListNotifications(r.Context(), 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list notifications")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleMarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("notificationId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid notificationId")
		return
	}
	if err := s.repo.MarkNotificationRead(r.Context(), id, time.Now().UTC()); errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "notification not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to mark notification read")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSavePushSubscription(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	p256dh := strings.TrimSpace(req.Keys.P256DH)
	authKey := strings.TrimSpace(req.Keys.Auth)
	if !isSafePushEndpoint(req.Endpoint) || len(p256dh) < 16 || len(p256dh) > 256 || len(authKey) < 16 || len(authKey) > 128 {
		writeError(w, http.StatusBadRequest, "valid HTTPS push endpoint and VAPID keys required")
		return
	}
	sub := domain.PushSubscription{
		ID:           uuid.New(),
		UserID:       p.ID,
		Endpoint:     strings.TrimSpace(req.Endpoint),
		P256DHKey:    p256dh,
		AuthKey:      authKey,
		UserAgent:    sanitizeUserAgent(r.UserAgent(), 200),
		CreatedAtUTC: time.Now().UTC(),
	}
	if err := s.repo.SavePushSubscription(r.Context(), sub); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save push subscription")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": sub.ID.String()})
}

func (s *Server) handleDeletePushSubscription(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Endpoint) == "" {
		writeError(w, http.StatusBadRequest, "endpoint required")
		return
	}
	if err := s.repo.DeletePushSubscription(r.Context(), p.ID, strings.TrimSpace(req.Endpoint)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete push subscription")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var (
	cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")
	siteLocalV6 = netip.MustParsePrefix("fec0::/10")
)

// isSafePushEndpoint validates Web Push subscription endpoints against SSRF (OWASP A10).
func isSafePushEndpoint(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 || len(trimmed) > 512 {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || strings.Contains(host, "%") {
		return false
	}
	if port := u.Port(); port != "" && port != "443" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".arpa") {
		return false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.Unmap()
		if !addr.IsGlobalUnicast() || addr.IsLoopback() || addr.IsPrivate() ||
			addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
			addr.IsMulticast() || addr.IsUnspecified() ||
			cgnatPrefix.Contains(addr) || nat64Prefix.Contains(addr) || siteLocalV6.Contains(addr) {
			return false
		}
	}
	return true
}

// sanitizeUserAgent strips NUL bytes and invalid UTF-8 and truncates on rune boundaries.
func sanitizeUserAgent(s string, maxRunes int) string {
	clean := strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if utf8.RuneCountInString(clean) <= maxRunes {
		return clean
	}
	runes := []rune(clean)
	return string(runes[:maxRunes])
}
