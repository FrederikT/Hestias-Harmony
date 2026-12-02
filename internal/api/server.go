package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/config"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	"github.com/hestias-harmony/hestias-harmony/internal/outbound"
	"github.com/hestias-harmony/hestias-harmony/internal/push"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
	"github.com/hestias-harmony/hestias-harmony/internal/weather"
)

const (
	sessionCookieName    = "hestia_session"
	maxJSONBodyBytes     = 64 * 1024
	maxIngestBytes       = 1024 * 1024
	maxHistorySpan       = 366 * 24 * time.Hour
	maxChartPoints       = 1500
	maxMetaLen           = 128
	maxArgonConcurrency  = 2
	loginRateWindow      = time.Minute
	loginRateMaxAttempts = 10
)

// Precomputed dummy Argon2id hash used when username is unknown (timing side-channel mitigation).
var dummyArgonHash = func() string {
	h, _ := auth.HashPassword("dummy-password-for-timing-mitigation")
	return h
}()

type loginBucket struct {
	count   int
	resetAt time.Time
}

type Server struct {
	cfg        config.Config
	repo       storage.Repository
	ingestSvc  *ingest.Service
	weatherSvc *weather.Service
	forwarder  outbound.ClimateForwarder
	pushDisp   *push.Dispatcher
	sseHub     *SSEHub
	logger     *slog.Logger
	mux        *http.ServeMux

	argonSem chan struct{}
	rateMu   sync.Mutex
	rateMap  map[string]*loginBucket
}

// SetWeatherService attaches an optional external weather provider service (FR-044, FR-045).
func (s *Server) SetWeatherService(ws *weather.Service) {
	s.weatherSvc = ws
}

// SetForwarder attaches an optional outbound adapter (e.g. Persephone's Sentinel, ADR 0004 / M6).
func (s *Server) SetForwarder(f outbound.ClimateForwarder) {
	s.forwarder = f
}

// SetPushDispatcher attaches an optional VAPID Web Push delivery worker (FR-040..043).
func (s *Server) SetPushDispatcher(d *push.Dispatcher) {
	s.pushDisp = d
}

func NewServer(cfg config.Config, repo storage.Repository, ingestSvc *ingest.Service, sseHub *SSEHub, logger *slog.Logger) *Server {
	s := &Server{
		cfg:       cfg,
		repo:      repo,
		ingestSvc: ingestSvc,
		sseHub:    sseHub,
		logger:    logger,
		mux:       http.NewServeMux(),
		argonSem:  make(chan struct{}, maxArgonConcurrency),
		rateMap:   make(map[string]*loginBucket),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.securityHeaders(s.corsMiddleware(s.mux))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/healthz", s.handleHealthz)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.csrfProtect(s.requireJSONContentType(s.handleLogin)))
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.csrfProtect(s.handleLogout))
	s.mux.HandleFunc("GET /api/v1/auth/me", s.requireReadAuth(s.handleMe))

	// Read-only climate endpoints (User, Admin, or Kiosk token)
	s.mux.HandleFunc("GET /api/v1/spaces", s.requireReadAuth(s.handleListSpaces))
	s.mux.HandleFunc("GET /api/v1/overview", s.requireReadAuth(s.handleOverview))
	s.mux.HandleFunc("GET /api/v1/history", s.requireReadAuth(s.handleHistory))
	s.mux.HandleFunc("GET /api/v1/export/csv", s.requireReadAuth(s.handleExportCSV))
	s.mux.HandleFunc("GET /api/v1/events/stream", s.requireReadAuth(s.handleSSEStream))

	// Sensors & calibration provenance (FR-008, FR-009)
	s.mux.HandleFunc("GET /api/v1/sensors", s.requireReadAuth(s.handleListSensors))
	s.mux.HandleFunc("PATCH /api/v1/sensors/{sensorId}", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleUpdateSensor))))
	s.mux.HandleFunc("PUT /api/v1/sensors/{sensorId}/forwarding", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleUpdateSensorForwarding))))
	s.mux.HandleFunc("GET /api/v1/sensors/{sensorId}/calibrations", s.requireReadAuth(s.handleListCalibrations))
	s.mux.HandleFunc("POST /api/v1/sensors/{sensorId}/calibrations", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleCreateCalibration))))

	// Optional outbound integrations (M6 — Persephone's Sentinel)
	s.mux.HandleFunc("GET /api/v1/integrations/sentinel/status", s.requireAdmin(s.handleSentinelStatus))

	// Configurable widget dashboards (FR-012, FR-013)
	s.mux.HandleFunc("GET /api/v1/dashboards", s.requireReadAuth(s.handleListDashboards))
	s.mux.HandleFunc("POST /api/v1/dashboards", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleSaveDashboard))))
	s.mux.HandleFunc("DELETE /api/v1/dashboards/{dashboardId}", s.csrfProtect(s.requireAdmin(s.handleDeleteDashboard)))

	// Comfort profiles, ventilation sessions, notifications & Web Push (M3)
	s.mux.HandleFunc("GET /api/v1/comfort-profiles", s.requireReadAuth(s.handleListComfortProfiles))
	s.mux.HandleFunc("POST /api/v1/comfort-profiles", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleSaveComfortProfile))))
	s.mux.HandleFunc("DELETE /api/v1/comfort-profiles/{profileId}", s.csrfProtect(s.requireAdmin(s.handleDeleteComfortProfile)))

	s.mux.HandleFunc("GET /api/v1/sessions", s.requireReadAuth(s.handleListSessions))
	s.mux.HandleFunc("POST /api/v1/sessions/start", s.csrfProtect(s.requireJSONContentType(s.requireUser(s.handleStartSession))))
	s.mux.HandleFunc("POST /api/v1/sessions/{sessionId}/stop", s.csrfProtect(s.requireUser(s.handleStopSession)))

	s.mux.HandleFunc("GET /api/v1/notifications", s.requireUser(s.handleListNotifications))
	s.mux.HandleFunc("POST /api/v1/notifications/{notificationId}/read", s.csrfProtect(s.requireUser(s.handleMarkNotificationRead)))
	s.mux.HandleFunc("GET /api/v1/push/vapid-public-key", s.requireUser(s.handleGetVAPIDPublicKey))
	s.mux.HandleFunc("POST /api/v1/push/subscriptions", s.csrfProtect(s.requireJSONContentType(s.requireUser(s.handleSavePushSubscription))))
	s.mux.HandleFunc("DELETE /api/v1/push/subscriptions", s.csrfProtect(s.requireJSONContentType(s.requireUser(s.handleDeletePushSubscription))))

	// Weather & Classical Pattern/Forecast Analytics (M4)
	s.mux.HandleFunc("GET /api/v1/weather", s.requireReadAuth(s.handleGetWeather))
	s.mux.HandleFunc("GET /api/v1/spaces/{spaceId}/analytics", s.requireReadAuth(s.handleSpaceAnalytics))

	// Monthly Reports & Retention Policies (M5)
	s.mux.HandleFunc("GET /api/v1/reports/monthly", s.requireUser(s.handleListMonthlyReports))
	s.mux.HandleFunc("POST /api/v1/reports/monthly/generate", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleGenerateMonthlyReport))))
	s.mux.HandleFunc("GET /api/v1/retention", s.requireAdmin(s.handleGetRetentionSettings))
	s.mux.HandleFunc("PUT /api/v1/retention", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleUpdateRetentionSettings))))

	// Admin-only space & token management
	s.mux.HandleFunc("POST /api/v1/spaces", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleCreateSpace))))
	s.mux.HandleFunc("PATCH /api/v1/spaces/{spaceId}", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleUpdateSpace))))
	s.mux.HandleFunc("DELETE /api/v1/spaces/{spaceId}", s.csrfProtect(s.requireAdmin(s.handleDeleteSpace)))

	s.mux.HandleFunc("GET /api/v1/tokens/collectors", s.requireAdmin(s.handleListCollectorTokens))
	s.mux.HandleFunc("POST /api/v1/tokens/collectors", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleCreateCollectorToken))))
	s.mux.HandleFunc("DELETE /api/v1/tokens/collectors/{tokenId}", s.csrfProtect(s.requireAdmin(s.handleRevokeCollectorToken)))

	s.mux.HandleFunc("GET /api/v1/tokens/kiosk", s.requireAdmin(s.handleListKioskTokens))
	s.mux.HandleFunc("POST /api/v1/tokens/kiosk", s.csrfProtect(s.requireJSONContentType(s.requireAdmin(s.handleCreateKioskToken))))
	s.mux.HandleFunc("DELETE /api/v1/tokens/kiosk/{tokenId}", s.csrfProtect(s.requireAdmin(s.handleRevokeKioskToken)))

	// Authenticated collector ingestion
	s.mux.HandleFunc("POST /api/v1/ingest/batch", s.requireJSONContentType(s.handleIngestBatch))
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := s.cfg.CORSAllowedOrigin; origin != "" {
			w.Header().Add("Vary", "Origin")
			if r.Header.Get("Origin") == origin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Kiosk-Token")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireJSONContentType(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
		if !strings.HasPrefix(ct, "application/json") {
			writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return
		}
		next(w, r)
	}
}

// csrfProtect mitigates cross-origin and same-site cross-port CSRF on cookie-authenticated mutations.
func (s *Server) csrfProtect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if fetchSite := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); fetchSite != "" {
			if fetchSite != "same-origin" && fetchSite != "none" {
				if s.cfg.CORSAllowedOrigin == "" || r.Header.Get("Origin") != s.cfg.CORSAllowedOrigin {
					writeError(w, http.StatusForbidden, "cross-site request blocked")
					return
				}
			}
		}
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			expectedHTTPS := "https://" + r.Host
			expectedHTTP := "http://" + r.Host
			if origin != expectedHTTPS && origin != expectedHTTP && (s.cfg.CORSAllowedOrigin == "" || origin != s.cfg.CORSAllowedOrigin) {
				writeError(w, http.StatusForbidden, "origin mismatch")
				return
			}
		}
		next(w, r)
	}
}

// authenticateRequest checks explicit kiosk credentials BEFORE ambient session cookies
// so a kiosk token can never silently escalate to an existing browser admin cookie.
func (s *Server) authenticateRequest(r *http.Request) (auth.Principal, string, bool) {
	ctx := r.Context()

	// 1. Explicit kiosk token takes strict precedence over ambient session cookies.
	kioskRaw := strings.TrimSpace(r.Header.Get("X-Kiosk-Token"))
	if kioskRaw == "" {
		if bearer := extractBearer(r); strings.HasPrefix(bearer, "htk_") {
			kioskRaw = bearer
		}
	}
	if kioskRaw != "" {
		tokHash := auth.HashToken(kioskRaw)
		kt, err := s.repo.GetActiveKioskTokenByHash(ctx, tokHash)
		if err != nil {
			s.auditWarn("kiosk_auth_failed", "remote", clientIP(r))
			return auth.Principal{}, "", false
		}
		_ = s.repo.TouchKioskToken(ctx, kt.ID, time.Now().UTC())
		return auth.Principal{
			Type:               "kiosk",
			ID:                 kt.ID,
			Username:           kt.Name,
			Role:               auth.RoleKiosk,
			DefaultDashboardID: kt.DefaultDashboardID,
		}, tokHash, true
	}

	// 2. Ambient household session cookie.
	if c, err := r.Cookie(sessionCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		tokHash := auth.HashToken(c.Value)
		sess, err := s.repo.GetSession(ctx, tokHash)
		if err == nil && sess.ExpiresAtUTC.After(time.Now().UTC()) {
			if user, err := s.repo.GetUserByID(ctx, sess.UserID); err == nil {
				return auth.Principal{
					Type:     "user",
					ID:       user.ID,
					Username: user.Username,
					Role:     user.Role,
				}, tokHash, true
			}
		}
	}

	return auth.Principal{}, "", false
}

func (s *Server) requireReadAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := s.authenticateRequest(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := s.authenticateRequest(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if p.Type != "user" || p.Role != auth.RoleAdmin {
			writeError(w, http.StatusForbidden, "admin role required")
			return
		}
		next(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.repo.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":            "ok",
		"syntheticDemoMode": s.cfg.SyntheticDemo,
		"timestampUtc":      time.Now().UTC(),
	})
}

func (s *Server) allowLoginAttempt(ip string, now time.Time) bool {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	if len(s.rateMap) > 512 {
		for k, v := range s.rateMap {
			if now.After(v.resetAt) {
				delete(s.rateMap, k)
			}
		}
	}
	b, ok := s.rateMap[ip]
	if !ok || now.After(b.resetAt) {
		s.rateMap[ip] = &loginBucket{count: 1, resetAt: now.Add(loginRateWindow)}
		return true
	}
	if b.count >= loginRateMaxAttempts {
		return false
	}
	b.count++
	return true
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.allowLoginAttempt(ip, time.Now().UTC()) {
		s.auditWarn("login_rate_limited", "remote", ip)
		writeError(w, http.StatusTooManyRequests, "too many login attempts; try again later")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	// Bound concurrent Argon2id evaluations to prevent memory/CPU DoS.
	select {
	case s.argonSem <- struct{}{}:
		defer func() { <-s.argonSem }()
	case <-time.After(2 * time.Second):
		writeError(w, http.StatusServiceUnavailable, "authentication service busy")
		return
	case <-r.Context().Done():
		return
	}

	username := strings.TrimSpace(req.Username)
	user, err := s.repo.GetUserByUsername(r.Context(), username)
	if err != nil {
		// Equalize timing against unknown usernames.
		_ = auth.VerifyPassword(req.Password, dummyArgonHash)
		s.auditWarn("login_failed", "username", username, "remote", ip)
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if !auth.VerifyPassword(req.Password, user.PasswordHash) {
		s.auditWarn("login_failed", "username", username, "remote", ip)
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	rawTok, _, tokHash, err := auth.GenerateOpaqueToken("hss")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	now := time.Now().UTC()
	if err := s.repo.CreateSession(r.Context(), auth.Session{
		TokenHash:    tokHash,
		UserID:       user.ID,
		ExpiresAtUTC: now.Add(s.cfg.SessionTTL),
		CreatedAtUTC: now,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist session")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawTok,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
	})
	s.auditInfo("login_succeeded", "userId", user.ID.String(), "role", string(user.Role), "remote", ip)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":       user.ID,
		"username": user.Username,
		"role":     user.Role,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		_ = s.repo.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleListSpaces(w http.ResponseWriter, r *http.Request) {
	overviews, err := s.buildSpaceOverviews(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load spaces")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": overviews})
}

func (s *Server) validateOutdoorReference(ctx context.Context, selfID uuid.UUID, refID *uuid.UUID) error {
	if refID == nil {
		return nil
	}
	if *refID == selfID {
		return errors.New("outdoorReferenceSpaceId cannot reference the same space")
	}
	ref, err := s.repo.GetSpace(ctx, *refID)
	if errors.Is(err, storage.ErrNotFound) {
		return errors.New("outdoorReferenceSpaceId does not exist")
	}
	if err != nil {
		return fmt.Errorf("lookup outdoor reference: %w", err)
	}
	if ref.ZoneType == domain.ZoneIndoor {
		return errors.New("outdoorReferenceSpaceId must reference an outdoor or sheltered_outdoor space")
	}
	return nil
}

func (s *Server) handleCreateSpace(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Name                    string          `json:"name"`
		ZoneType                domain.ZoneType `json:"zoneType"`
		GroupName               *string         `json:"groupName"`
		OutdoorReferenceSpaceID *uuid.UUID      `json:"outdoorReferenceSpaceId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 || !req.ZoneType.IsValid() {
		writeError(w, http.StatusBadRequest, "valid name (1..80 chars) and zoneType (indoor, sheltered_outdoor, outdoor) required")
		return
	}
	if req.GroupName != nil && len(*req.GroupName) > maxMetaLen {
		writeError(w, http.StatusBadRequest, "groupName exceeds 128 characters")
		return
	}

	newID := uuid.New()
	if err := s.validateOutdoorReference(r.Context(), newID, req.OutdoorReferenceSpaceID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	now := time.Now().UTC()
	sp := domain.Space{
		ID:                      newID,
		Name:                    name,
		ZoneType:                req.ZoneType,
		GroupName:               req.GroupName,
		OutdoorReferenceSpaceID: req.OutdoorReferenceSpaceID,
		CreatedAtUTC:            now,
		UpdatedAtUTC:            now,
	}
	if err := s.repo.CreateSpace(r.Context(), sp); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create space")
		return
	}
	s.auditInfo("space_created", "spaceId", sp.ID.String(), "zoneType", string(sp.ZoneType))
	writeJSON(w, http.StatusCreated, sp)
}

func (s *Server) handleUpdateSpace(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("spaceId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid spaceId")
		return
	}
	existing, err := s.repo.GetSpace(r.Context(), id)
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch space")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Name                    *string          `json:"name"`
		ZoneType                *domain.ZoneType `json:"zoneType"`
		GroupName               *string          `json:"groupName"`
		OutdoorReferenceSpaceID *uuid.UUID       `json:"outdoorReferenceSpaceId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" || len(trimmed) > 80 {
			writeError(w, http.StatusBadRequest, "invalid space name")
			return
		}
		existing.Name = trimmed
	}
	if req.ZoneType != nil {
		if !req.ZoneType.IsValid() {
			writeError(w, http.StatusBadRequest, "invalid zoneType")
			return
		}
		existing.ZoneType = *req.ZoneType
	}
	if req.GroupName != nil {
		if len(*req.GroupName) > maxMetaLen {
			writeError(w, http.StatusBadRequest, "groupName exceeds 128 characters")
			return
		}
		existing.GroupName = req.GroupName
	}
	if req.OutdoorReferenceSpaceID != nil {
		if err := s.validateOutdoorReference(r.Context(), existing.ID, req.OutdoorReferenceSpaceID); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.OutdoorReferenceSpaceID = req.OutdoorReferenceSpaceID
	}
	existing.UpdatedAtUTC = time.Now().UTC()

	if err := s.repo.UpdateSpace(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update space")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteSpace(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("spaceId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid spaceId")
		return
	}
	if err := s.repo.DeleteSpace(r.Context(), id); errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete space")
		return
	}
	s.auditInfo("space_deleted", "spaceId", id.String())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	spaces, err := s.buildSpaceOverviews(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compute overview")
		return
	}
	overview := domain.HouseOverview{
		GeneratedAtUTC:    time.Now().UTC(),
		SyntheticDemoMode: s.cfg.SyntheticDemo,
		IndoorSummary:     domain.ComputeHouseIndoorSummary(spaces),
		Spaces:            spaces,
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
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

	now := time.Now().UTC()
	fromUTC, toUTC, err := resolveTimeRange(q.Get("range"), q.Get("from"), q.Get("to"), now)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	parts := strings.Split(rawIDs, ",")
	if len(parts) > 20 {
		writeError(w, http.StatusBadRequest, "at most 20 spaceIds allowed per request")
		return
	}

	seen := make(map[uuid.UUID]struct{}, len(parts))
	queryCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	series := make([]domain.HistorySeries, 0, len(parts))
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

		sp, err := s.repo.GetSpace(queryCtx, id)
		if errors.Is(err, storage.ErrNotFound) {
			continue
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to fetch space")
			return
		}
		obs, err := s.repo.GetHistory(queryCtx, id, metric, fromUTC, toUTC)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to fetch history")
			return
		}
		unit := "°C"
		points := make([]domain.TimeSeriesPoint, 0, len(obs))
		for _, o := range obs {
			unit = o.Unit
			points = append(points, domain.TimeSeriesPoint{
				ObservedAtUTC: o.ObservedAtUTC.UTC(),
				Value:         o.CorrectedValue,
				RawValue:      o.RawValue,
				QualityStatus: o.QualityStatus,
			})
		}
		stats := domain.ComputeTimeWeightedStats(points, fromUTC, toUTC, s.cfg.StaleThreshold)
		series = append(series, domain.HistorySeries{
			SpaceID:   sp.ID,
			SpaceName: sp.Name,
			ZoneType:  sp.ZoneType,
			Unit:      unit,
			Points:    downsamplePoints(points, maxChartPoints),
			Stats:     stats,
		})
	}

	writeJSON(w, http.StatusOK, domain.HistoryResponse{
		Metric:  metric,
		FromUTC: fromUTC,
		ToUTC:   toUTC,
		Series:  series,
	})
}

func (s *Server) handleIngestBatch(w http.ResponseWriter, r *http.Request) {
	token := extractBearer(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "collector bearer token required")
		return
	}
	ct, err := s.repo.GetActiveCollectorTokenByHash(r.Context(), auth.HashToken(token))
	if err != nil {
		s.auditWarn("collector_auth_failed", "remote", clientIP(r))
		writeError(w, http.StatusUnauthorized, "invalid or revoked collector token")
		return
	}
	_ = s.repo.TouchCollectorToken(r.Context(), ct.ID, time.Now().UTC())

	r.Body = http.MaxBytesReader(w, r.Body, maxIngestBytes)
	// External HTTP DTO intentionally omits SpaceID so collectors cannot reassign sensors across spaces.
	var wireReq struct {
		SourceSystem string             `json:"sourceSystem"`
		Observations []ingest.BatchItem `json:"observations"`
	}
	if err := json.NewDecoder(r.Body).Decode(&wireReq); err != nil {
		writeError(w, http.StatusBadRequest, "invalid ingest batch JSON")
		return
	}
	if len(wireReq.Observations) == 0 || len(wireReq.Observations) > ingest.MaxBatchSize {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("observations must contain 1..%d items", ingest.MaxBatchSize))
		return
	}
	for i := range wireReq.Observations {
		wireReq.Observations[i].SpaceID = nil
	}

	res, err := s.ingestSvc.IngestBatch(r.Context(), &ct.ID, ingest.BatchRequest{
		SourceSystem: wireReq.SourceSystem,
		Observations: wireReq.Observations,
	})
	if err != nil {
		s.auditWarn("ingest_storage_error", "collectorId", ct.ID.String(), "err", err.Error())
		writeError(w, http.StatusServiceUnavailable, "failed to persist ingest batch; retry later")
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

func (s *Server) handleSSEStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	principal, tokHash, authOK := s.authenticateRequest(r)
	if !authOK {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	ch, cancel, accepted := s.sseHub.Subscribe()
	if !accepted {
		writeError(w, http.StatusServiceUnavailable, "too many active live streams")
		return
	}
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("Connection", "keep-alive")

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "event: update\ndata: %s\n\n", msg)
			flusher.Flush()
		case <-keepAlive.C:
			// Re-validate session or kiosk token so logout/revocation terminates live streams.
			if !s.isCredentialStillValid(r.Context(), principal.Type, tokHash) {
				return
			}
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) isCredentialStillValid(ctx context.Context, principalType, tokHash string) bool {
	if tokHash == "" {
		return false
	}
	if principalType == "kiosk" {
		_, err := s.repo.GetActiveKioskTokenByHash(ctx, tokHash)
		return err == nil
	}
	sess, err := s.repo.GetSession(ctx, tokHash)
	return err == nil && sess.ExpiresAtUTC.After(time.Now().UTC())
}

func (s *Server) handleListCollectorTokens(w http.ResponseWriter, r *http.Request) {
	items, err := s.repo.ListCollectorTokens(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list collector tokens")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCollectorToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > maxMetaLen {
		writeError(w, http.StatusBadRequest, "token name (1..128 chars) required")
		return
	}
	raw, prefix, hash, err := auth.GenerateOpaqueToken("hct")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}
	tok := auth.CollectorToken{
		ID:           uuid.New(),
		Name:         name,
		TokenPrefix:  prefix,
		TokenHash:    hash,
		CreatedAtUTC: time.Now().UTC(),
	}
	if err := s.repo.CreateCollectorToken(r.Context(), tok); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save collector token")
		return
	}
	s.auditInfo("collector_token_created", "tokenId", tok.ID.String(), "name", tok.Name)
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":    tok,
		"rawToken": raw,
	})
}

func (s *Server) handleRevokeCollectorToken(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("tokenId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tokenId")
		return
	}
	if err := s.repo.RevokeCollectorToken(r.Context(), id, time.Now().UTC()); errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "token not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke token")
		return
	}
	s.auditInfo("collector_token_revoked", "tokenId", id.String())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListKioskTokens(w http.ResponseWriter, r *http.Request) {
	items, err := s.repo.ListKioskTokens(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list kiosk tokens")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateKioskToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	var req struct {
		Name               string  `json:"name"`
		DefaultDashboardID *string `json:"defaultDashboardId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > maxMetaLen {
		writeError(w, http.StatusBadRequest, "token name (1..128 chars) required")
		return
	}
	if req.DefaultDashboardID != nil && len(*req.DefaultDashboardID) > maxMetaLen {
		writeError(w, http.StatusBadRequest, "defaultDashboardId exceeds 128 characters")
		return
	}
	raw, prefix, hash, err := auth.GenerateOpaqueToken("htk")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate token")
		return
	}
	tok := auth.KioskToken{
		ID:                 uuid.New(),
		Name:               name,
		TokenPrefix:        prefix,
		TokenHash:          hash,
		DefaultDashboardID: req.DefaultDashboardID,
		CreatedAtUTC:       time.Now().UTC(),
	}
	if err := s.repo.CreateKioskToken(r.Context(), tok); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save kiosk token")
		return
	}
	s.auditInfo("kiosk_token_created", "tokenId", tok.ID.String(), "name", tok.Name)
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":    tok,
		"rawToken": raw,
	})
}

func (s *Server) handleRevokeKioskToken(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("tokenId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tokenId")
		return
	}
	if err := s.repo.RevokeKioskToken(r.Context(), id, time.Now().UTC()); errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, "token not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke token")
		return
	}
	s.auditInfo("kiosk_token_revoked", "tokenId", id.String())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) buildSpaceOverviews(ctx context.Context) ([]domain.SpaceOverview, error) {
	spaces, err := s.repo.ListSpaces(ctx)
	if err != nil {
		return nil, err
	}
	latestMap, err := s.repo.GetAllLatestObservations(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	latestTempBySpace := make(map[uuid.UUID]float64)
	overviews := make([]domain.SpaceOverview, 0, len(spaces))

	for _, sp := range spaces {
		obs := latestMap[sp.ID]
		caps := make([]domain.MetricType, 0, len(obs))
		readings := make([]domain.MetricReadingView, 0, len(obs))
		status := domain.SpaceStatusNoData
		tempStale := false

		for _, o := range obs {
			caps = append(caps, o.MetricType)
			qStatus := o.QualityStatus
			if now.Sub(o.ObservedAtUTC) > s.cfg.StaleThreshold {
				qStatus = domain.QualityStale
				if o.MetricType == domain.MetricTemperature {
					tempStale = true
				}
				if status != domain.SpaceStatusOnline {
					status = domain.SpaceStatusStale
				}
			} else {
				status = domain.SpaceStatusOnline
			}
			readings = append(readings, domain.MetricReadingView{
				MetricType:    o.MetricType,
				Value:         o.CorrectedValue,
				RawValue:      o.RawValue,
				Unit:          o.Unit,
				ObservedAtUTC: o.ObservedAtUTC.UTC(),
				EvidenceType:  o.EvidenceType,
				QualityStatus: qStatus,
			})
			if o.MetricType == domain.MetricTemperature && qStatus == domain.QualityOK {
				latestTempBySpace[sp.ID] = o.CorrectedValue
			}
		}
		// Mandatory temperature staleness always marks the space stale.
		if tempStale {
			status = domain.SpaceStatusStale
		}

		overviews = append(overviews, domain.SpaceOverview{
			ID:                      sp.ID,
			Name:                    sp.Name,
			ZoneType:                sp.ZoneType,
			GroupName:               sp.GroupName,
			OutdoorReferenceSpaceID: sp.OutdoorReferenceSpaceID,
			Capabilities:            caps,
			Status:                  status,
			LatestReadings:          readings,
		})
	}

	allProfiles, _ := s.repo.ListComfortProfiles(ctx, nil)
	profilesBySpace := make(map[uuid.UUID][]domain.ComfortProfile)
	for _, p := range allProfiles {
		profilesBySpace[p.SpaceID] = append(profilesBySpace[p.SpaceID], p)
	}
	readingsBySpace := make(map[uuid.UUID][]domain.MetricReadingView, len(overviews))
	for _, ov := range overviews {
		readingsBySpace[ov.ID] = ov.LatestReadings
	}

	nowLocal := now
	if s.cfg.Location != nil {
		nowLocal = now.In(s.cfg.Location)
	}

	for i := range overviews {
		sp := &overviews[i]
		if sp.ZoneType != domain.ZoneIndoor {
			continue
		}

		activeProfile := domain.SelectActiveProfile(profilesBySpace[sp.ID], nowLocal)
		sp.Comfort = domain.EvaluateComfort(sp.LatestReadings, activeProfile, sp.ZoneType)

		activeSession, _ := s.repo.GetActiveVentilationSession(ctx, sp.ID)
		sp.ActiveSession = activeSession

		var outReadings []domain.MetricReadingView
		if sp.OutdoorReferenceSpaceID != nil {
			outReadings = readingsBySpace[*sp.OutdoorReferenceSpaceID]
		}
		sp.Ventilation = domain.EvaluateVentilation(sp.ZoneType, sp.LatestReadings, outReadings, activeProfile, activeSession)

		if indoorTemp, ok := latestTempBySpace[sp.ID]; ok {
			var outTemp *float64
			if sp.OutdoorReferenceSpaceID != nil {
				if ot, exists := latestTempBySpace[*sp.OutdoorReferenceSpaceID]; exists {
					val := ot
					outTemp = &val
				}
			}
			msg, ev, delta := domain.EvaluateTemperatureAdvisory(indoorTemp, outTemp, sp.ZoneType)
			sp.AdvisorySummary = msg
			sp.AdvisoryEvidenceType = ev
			sp.TemperatureDeltaVsOutdoorC = delta
		}

		// Emit deduplicated, quiet-hour-aware persistent notifications (FR-024, FR-040..043).
		if sp.Ventilation != nil && !domain.IsInQuietHours(activeProfile, nowLocal) {
			if sp.Ventilation.Action == domain.ActionStopVentilation && len(sp.Ventilation.Reasons) > 0 {
				spID := sp.ID
				title := fmt.Sprintf("%s: Consider ending ventilation", sp.Name)
				if created, _ := s.repo.CreateNotificationIfNotRecent(ctx, domain.Notification{
					ID:                uuid.New(),
					SpaceID:           &spID,
					DedupKey:          fmt.Sprintf("vent_stop:%s", sp.ID.String()),
					Category:          "ventilation_stop",
					Severity:          "info",
					Title:             title,
					Body:              sp.Ventilation.Reasons[0],
					Reason:            sp.Ventilation.Reasons[0],
					RecommendedAction: "Stop ventilation session",
					EvidenceType:      sp.Ventilation.EvidenceType,
					CreatedAtUTC:      now,
				}, 30*time.Minute); created && s.pushDisp != nil {
					s.pushDisp.Enqueue(push.Payload{
						Title:    title,
						Body:     sp.Ventilation.Reasons[0],
						Category: "ventilation_stop",
						Severity: "info",
						URL:      "/",
					})
				}
			} else if sp.Ventilation.Action == domain.ActionVentilateNow && sp.Ventilation.Priority >= 70 && len(sp.Ventilation.Reasons) > 0 {
				spID := sp.ID
				title := fmt.Sprintf("%s: Favorable ventilation window", sp.Name)
				if created, _ := s.repo.CreateNotificationIfNotRecent(ctx, domain.Notification{
					ID:                uuid.New(),
					SpaceID:           &spID,
					DedupKey:          fmt.Sprintf("vent_start:%s", sp.ID.String()),
					Category:          "ventilation_start",
					Severity:          "info",
					Title:             title,
					Body:              sp.Ventilation.Reasons[0],
					Reason:            sp.Ventilation.Reasons[0],
					RecommendedAction: "Start ventilation",
					EvidenceType:      sp.Ventilation.EvidenceType,
					CreatedAtUTC:      now,
				}, 60*time.Minute); created && s.pushDisp != nil {
					s.pushDisp.Enqueue(push.Payload{
						Title:    title,
						Body:     sp.Ventilation.Reasons[0],
						Category: "ventilation_start",
						Severity: "info",
						URL:      "/",
					})
				}
			}
		}
	}

	return overviews, nil
}

func resolveTimeRange(rangeParam, fromRaw, toRaw string, now time.Time) (time.Time, time.Time, error) {
	if rangeParam == "custom" || (fromRaw != "" && toRaw != "") {
		from, err := time.Parse(time.RFC3339, fromRaw)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("invalid RFC3339 'from' timestamp")
		}
		to, err := time.Parse(time.RFC3339, toRaw)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("invalid RFC3339 'to' timestamp")
		}
		if !to.After(from) {
			return time.Time{}, time.Time{}, errors.New("'to' must be after 'from'")
		}
		if to.Sub(from) > maxHistorySpan {
			return time.Time{}, time.Time{}, errors.New("custom range cannot exceed 366 days")
		}
		return from.UTC(), to.UTC(), nil
	}
	switch rangeParam {
	case "", "24h":
		return now.Add(-24 * time.Hour), now, nil
	case "7d":
		return now.Add(-7 * 24 * time.Hour), now, nil
	case "30d":
		return now.Add(-30 * 24 * time.Hour), now, nil
	case "365d":
		return now.Add(-365 * 24 * time.Hour), now, nil
	default:
		return time.Time{}, time.Time{}, errors.New("unsupported range; use 24h, 7d, 30d, 365d, or custom")
	}
}

func downsamplePoints(points []domain.TimeSeriesPoint, maxPts int) []domain.TimeSeriesPoint {
	if len(points) <= maxPts || maxPts < 2 {
		return points
	}
	out := make([]domain.TimeSeriesPoint, 0, maxPts)
	step := float64(len(points)-1) / float64(maxPts-1)
	for i := 0; i < maxPts; i++ {
		idx := int(float64(i) * step)
		if idx >= len(points) {
			idx = len(points) - 1
		}
		out = append(out, points[idx])
	}
	return out
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) auditInfo(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Info(msg, args...)
	}
}

func (s *Server) auditWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func extractBearer(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
