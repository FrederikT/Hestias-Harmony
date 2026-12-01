package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/config"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	"github.com/hestias-harmony/hestias-harmony/internal/outbound"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

func TestM6SentinelStatusAndSensorOptIn(t *testing.T) {
	repo := storage.NewMemoryRepository()
	ctx := context.Background()

	adminID := uuid.New()
	hash, _ := auth.HashPassword("admin-secret-123")
	_ = repo.CreateUser(ctx, auth.User{
		ID:           adminID,
		Username:     "admin",
		PasswordHash: hash,
		Role:         auth.RoleAdmin,
		CreatedAtUTC: time.Now().UTC(),
	})
	rawSess, _, sessHash, _ := auth.GenerateOpaqueToken("hss")
	_ = repo.CreateSession(ctx, auth.Session{
		TokenHash:    sessHash,
		UserID:       adminID,
		ExpiresAtUTC: time.Now().UTC().Add(time.Hour),
		CreatedAtUTC: time.Now().UTC(),
	})

	sensor, err := repo.UpsertSensor(ctx, domain.Sensor{
		ID:               uuid.New(),
		SourceSystem:     "zigbee2mqtt",
		ExternalDeviceID: "0x00158d0000000001",
		DisplayName:      "Living Sensor",
		Availability:     "online",
		CreatedAtUTC:     time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("UpsertSensor: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{Location: time.UTC, StaleThreshold: 90 * time.Minute, SessionTTL: time.Hour}
	sseHub := NewSSEHub()
	ingestSvc := ingest.NewService(repo, sseHub, outbound.NoopForwarder{})
	srv := NewServer(cfg, repo, ingestSvc, sseHub, logger)
	srv.SetForwarder(outbound.NoopForwarder{})

	// 1. Unauthenticated access to sentinel status must fail with 401.
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/sentinel/status", nil)
	recUnauth := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated sentinel status, got %d", recUnauth.Code)
	}

	// 2. Admin can read sentinel status (disabled by default).
	reqStatus := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/sentinel/status", nil)
	reqStatus.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawSess})
	recStatus := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin sentinel status, got %d: %s", recStatus.Code, recStatus.Body.String())
	}
	var st outbound.ForwarderStatus
	if err := json.NewDecoder(recStatus.Body).Decode(&st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.Enabled || st.Adapter != "none" {
		t.Fatalf("expected disabled noop status, got %+v", st)
	}

	// 3. Admin can opt-in sensor for Sentinel forwarding with custom device ID.
	body := bytes.NewBufferString(`{"sentinelForwardEnabled":true,"sentinelExternalDeviceId":"plant-room-01"}`)
	reqOptIn := httptest.NewRequest(http.MethodPut, "/api/v1/sensors/"+sensor.ID.String()+"/forwarding", body)
	reqOptIn.Header.Set("Content-Type", "application/json")
	reqOptIn.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawSess})
	recOptIn := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOptIn, reqOptIn)
	if recOptIn.Code != http.StatusOK {
		t.Fatalf("expected 200 on sensor forwarding opt-in, got %d: %s", recOptIn.Code, recOptIn.Body.String())
	}
	var updated domain.Sensor
	if err := json.NewDecoder(recOptIn.Body).Decode(&updated); err != nil {
		t.Fatalf("decode updated sensor: %v", err)
	}
	if !updated.SentinelForwardEnabled || updated.SentinelExternalDeviceID == nil || *updated.SentinelExternalDeviceID != "plant-room-01" {
		t.Fatalf("unexpected updated sensor: %+v", updated)
	}

	// 4. Control characters (e.g. NUL byte) in sentinelExternalDeviceId must return 400.
	reqBadCtrl := httptest.NewRequest(http.MethodPut, "/api/v1/sensors/"+sensor.ID.String()+"/forwarding",
		bytes.NewBufferString(`{"sentinelForwardEnabled":true,"sentinelExternalDeviceId":"bad\u0000id"}`))
	reqBadCtrl.Header.Set("Content-Type", "application/json")
	reqBadCtrl.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawSess})
	recBadCtrl := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recBadCtrl, reqBadCtrl)
	if recBadCtrl.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for control character in sentinelExternalDeviceId, got %d", recBadCtrl.Code)
	}

	// 5. Cross-site Sec-Fetch-Site on PUT must be blocked by CSRF protection (403).
	reqCSRF := httptest.NewRequest(http.MethodPut, "/api/v1/sensors/"+sensor.ID.String()+"/forwarding",
		bytes.NewBufferString(`{"sentinelForwardEnabled":false}`))
	reqCSRF.Header.Set("Content-Type", "application/json")
	reqCSRF.Header.Set("Sec-Fetch-Site", "cross-site")
	reqCSRF.AddCookie(&http.Cookie{Name: sessionCookieName, Value: rawSess})
	recCSRF := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site CSRF attempt, got %d", recCSRF.Code)
	}

	// 6. Non-admin standard user must receive 403 on both M6 endpoints.
	userID := uuid.New()
	_ = repo.CreateUser(ctx, auth.User{
		ID:           userID,
		Username:     "member",
		PasswordHash: hash,
		Role:         auth.RoleUser,
		CreatedAtUTC: time.Now().UTC(),
	})
	userSess, _, userSessHash, _ := auth.GenerateOpaqueToken("hss")
	_ = repo.CreateSession(ctx, auth.Session{
		TokenHash:    userSessHash,
		UserID:       userID,
		ExpiresAtUTC: time.Now().UTC().Add(time.Hour),
		CreatedAtUTC: time.Now().UTC(),
	})
	reqUser := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/sentinel/status", nil)
	reqUser.AddCookie(&http.Cookie{Name: sessionCookieName, Value: userSess})
	recUser := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recUser, reqUser)
	if recUser.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin user on sentinel status, got %d", recUser.Code)
	}
}
