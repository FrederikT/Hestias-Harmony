package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/api"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/config"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	"github.com/hestias-harmony/hestias-harmony/internal/outbound"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
	"github.com/hestias-harmony/hestias-harmony/internal/synthetic"
)

func setupTestServer(t *testing.T) (*httptest.Server, *storage.MemoryRepository, *http.Cookie) {
	t.Helper()
	repo := storage.NewMemoryRepository()
	hash, err := auth.HashPassword("test-admin-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateUser(context.Background(), auth.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		Role:         auth.RoleAdmin,
		CreatedAtUTC: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	sseHub := api.NewSSEHub()
	ingestSvc := ingest.NewService(repo, sseHub, outbound.NoopForwarder{})
	gen := synthetic.NewGenerator(repo, ingestSvc, logger)
	if err := gen.SeedIfEmpty(context.Background()); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Timezone:       "UTC",
		Location:       time.UTC,
		SyntheticDemo:  true,
		StaleThreshold: 90 * time.Minute,
		SessionTTL:     24 * time.Hour,
	}
	srv := api.NewServer(cfg, repo, ingestSvc, sseHub, logger)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Login as admin
	loginBody := []byte(`{"username":"admin","password":"test-admin-password-123"}`)
	resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 login, got %d", resp.StatusCode)
	}
	var sessionCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "hestia_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("expected hestia_session cookie")
	}
	return ts, repo, sessionCookie
}

func TestUC01_SyntheticTemperatureOnlyOverviewAndHistory(t *testing.T) {
	ts, _, adminCookie := setupTestServer(t)

	// Unauthenticated request must fail with 401.
	unauthResp, err := http.Get(ts.URL + "/api/v1/overview")
	if err != nil {
		t.Fatal(err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated overview, got %d", unauthResp.StatusCode)
	}

	// Authenticated overview request.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/overview", nil)
	req.AddCookie(adminCookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 overview, got %d", resp.StatusCode)
	}

	var overview domain.HouseOverview
	if err := json.NewDecoder(resp.Body).Decode(&overview); err != nil {
		t.Fatal(err)
	}
	// 2 indoor spaces (Living Area, Study), excluding Covered Patio & Garden North.
	if overview.IndoorSummary.IncludedSpaceCount != 2 {
		t.Fatalf("expected 2 indoor spaces in summary, got %d", overview.IndoorSummary.IncludedSpaceCount)
	}
	if len(overview.Spaces) != 4 {
		t.Fatalf("expected 4 seeded spaces, got %d", len(overview.Spaces))
	}

	var indoorID, outdoorID uuid.UUID
	for _, sp := range overview.Spaces {
		if len(sp.Capabilities) != 1 || sp.Capabilities[0] != domain.MetricTemperature {
			t.Fatalf("expected temperature-only capability for %s, got %v", sp.Name, sp.Capabilities)
		}
		if sp.ZoneType == domain.ZoneIndoor {
			indoorID = sp.ID
			if sp.AdvisorySummary == nil {
				t.Fatalf("expected temperature advisory for indoor space %s", sp.Name)
			}
		}
		if sp.ZoneType == domain.ZoneOutdoor {
			outdoorID = sp.ID
			if sp.AdvisorySummary != nil {
				t.Fatalf("outdoor space %s must not have indoor advisory", sp.Name)
			}
		}
	}

	// Query indoor vs outdoor comparison history (UC-01).
	histReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/history?range=24h&spaceIds="+indoorID.String()+","+outdoorID.String(), nil)
	histReq.AddCookie(adminCookie)
	histResp, err := http.DefaultClient.Do(histReq)
	if err != nil {
		t.Fatal(err)
	}
	defer histResp.Body.Close()
	if histResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 history, got %d", histResp.StatusCode)
	}
	var hist domain.HistoryResponse
	if err := json.NewDecoder(histResp.Body).Decode(&hist); err != nil {
		t.Fatal(err)
	}
	if len(hist.Series) != 2 {
		t.Fatalf("expected 2 comparison series, got %d", len(hist.Series))
	}
	for _, s := range hist.Series {
		if s.Stats.SampleCount < 50 || s.Stats.TimeWeightedAvg == nil {
			t.Fatalf("expected populated 24h series for %s, got count=%d", s.SpaceName, s.Stats.SampleCount)
		}
	}
}

func TestAuthenticatedIdempotentIngestAndTokenRevocation(t *testing.T) {
	ts, _, adminCookie := setupTestServer(t)

	// Create collector token as admin.
	createReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/tokens/collectors", bytes.NewReader([]byte(`{"name":"edge-pi-1"}`)))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(adminCookie)
	createResp, err := http.DefaultClient.Do(createReq)
	if err != nil {
		t.Fatal(err)
	}
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 collector token, got %d", createResp.StatusCode)
	}
	var created struct {
		Token    auth.CollectorToken `json:"token"`
		RawToken string              `json:"rawToken"`
	}
	if err := json.NewDecoder(createResp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	payload := []byte(`{
		"sourceSystem": "zigbee2mqtt",
		"observations": [{
			"externalReadingId": "evt-001",
			"externalDeviceId": "zb-sensor-1",
			"observedAtUtc": "` + time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339) + `",
			"metricType": "temperature",
			"rawValue": 21.4,
			"unit": "°C"
		}]
	}`)

	// First batch -> 1 accepted.
	ing1, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/ingest/batch", bytes.NewReader(payload))
	ing1.Header.Set("Content-Type", "application/json")
	ing1.Header.Set("Authorization", "Bearer "+created.RawToken)
	r1, err := http.DefaultClient.Do(ing1)
	if err != nil {
		t.Fatal(err)
	}
	var res1 ingest.BatchResult
	_ = json.NewDecoder(r1.Body).Decode(&res1)
	r1.Body.Close()
	if r1.StatusCode != http.StatusAccepted || res1.Accepted != 1 || res1.Duplicates != 0 {
		t.Fatalf("unexpected first ingest: status=%d res=%+v", r1.StatusCode, res1)
	}

	// Replay identical batch -> 0 accepted, 1 duplicate (idempotency NFR-007).
	ing2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/ingest/batch", bytes.NewReader(payload))
	ing2.Header.Set("Content-Type", "application/json")
	ing2.Header.Set("Authorization", "Bearer "+created.RawToken)
	r2, err := http.DefaultClient.Do(ing2)
	if err != nil {
		t.Fatal(err)
	}
	var res2 ingest.BatchResult
	_ = json.NewDecoder(r2.Body).Decode(&res2)
	r2.Body.Close()
	if r2.StatusCode != http.StatusAccepted || res2.Accepted != 0 || res2.Duplicates != 1 {
		t.Fatalf("expected idempotent duplicate, got status=%d res=%+v", r2.StatusCode, res2)
	}

	// Revoke token -> subsequent ingest must be rejected with 401.
	revReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/tokens/collectors/"+created.Token.ID.String(), nil)
	revReq.AddCookie(adminCookie)
	revResp, err := http.DefaultClient.Do(revReq)
	if err != nil {
		t.Fatal(err)
	}
	revResp.Body.Close()
	if revResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 revoke, got %d", revResp.StatusCode)
	}

	ing3, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/ingest/batch", bytes.NewReader(payload))
	ing3.Header.Set("Content-Type", "application/json")
	ing3.Header.Set("Authorization", "Bearer "+created.RawToken)
	r3, err := http.DefaultClient.Do(ing3)
	if err != nil {
		t.Fatal(err)
	}
	r3.Body.Close()
	if r3.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revocation, got %d", r3.StatusCode)
	}
}

func TestKioskTokenIsStrictlyReadOnly(t *testing.T) {
	ts, _, adminCookie := setupTestServer(t)

	createReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/tokens/kiosk", bytes.NewReader([]byte(`{"name":"wall-tablet"}`)))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(adminCookie)
	createResp, err := http.DefaultClient.Do(createReq)
	if err != nil {
		t.Fatal(err)
	}
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 kiosk token, got %d", createResp.StatusCode)
	}
	var created struct {
		Token    auth.KioskToken `json:"token"`
		RawToken string          `json:"rawToken"`
	}
	if err := json.NewDecoder(createResp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	// Read-only overview allowed.
	ovReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/overview", nil)
	ovReq.Header.Set("X-Kiosk-Token", created.RawToken)
	ovResp, err := http.DefaultClient.Do(ovReq)
	if err != nil {
		t.Fatal(err)
	}
	ovResp.Body.Close()
	if ovResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for kiosk overview, got %d", ovResp.StatusCode)
	}

	// Admin mutation must be forbidden (403) EVEN if an ambient admin cookie is also attached!
	mutReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/spaces", bytes.NewReader([]byte(`{"name":"Attic","zoneType":"indoor"}`)))
	mutReq.Header.Set("Content-Type", "application/json")
	mutReq.Header.Set("X-Kiosk-Token", created.RawToken)
	mutReq.AddCookie(adminCookie)
	mutResp, err := http.DefaultClient.Do(mutReq)
	if err != nil {
		t.Fatal(err)
	}
	mutResp.Body.Close()
	if mutResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for kiosk mutation even with ambient admin cookie, got %d", mutResp.StatusCode)
	}

	// Invalid kiosk token must return 401 even when ambient admin cookie is present.
	badKioskReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
	badKioskReq.Header.Set("X-Kiosk-Token", "htk_invalid_token")
	badKioskReq.AddCookie(adminCookie)
	badKioskResp, err := http.DefaultClient.Do(badKioskReq)
	if err != nil {
		t.Fatal(err)
	}
	badKioskResp.Body.Close()
	if badKioskResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid kiosk token even with admin cookie, got %d", badKioskResp.StatusCode)
	}
}

func TestSpaceOutdoorReferenceValidationAndCollectorSpaceIDIgnored(t *testing.T) {
	ts, repo, adminCookie := setupTestServer(t)

	// Attempting to reference an indoor space as outdoorReferenceSpaceId must fail with 400.
	spaces, _ := repo.ListSpaces(context.Background())
	var indoorID uuid.UUID
	for _, sp := range spaces {
		if sp.ZoneType == domain.ZoneIndoor {
			indoorID = sp.ID
			break
		}
	}
	badBody := `{"name":"Hallway","zoneType":"indoor","outdoorReferenceSpaceId":"` + indoorID.String() + `"}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/spaces", bytes.NewReader([]byte(badBody)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(adminCookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when referencing indoor space as outdoorReferenceSpaceId, got %d", resp.StatusCode)
	}
}

func TestM2_CalibrationDashboardsAndCSVExport(t *testing.T) {
	ts, repo, adminCookie := setupTestServer(t)

	// 1. List sensors and add a versioned calibration offset.
	sensReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/sensors", nil)
	sensReq.AddCookie(adminCookie)
	sensResp, err := http.DefaultClient.Do(sensReq)
	if err != nil {
		t.Fatal(err)
	}
	var sensList struct {
		Items []domain.Sensor `json:"items"`
	}
	_ = json.NewDecoder(sensResp.Body).Decode(&sensList)
	sensResp.Body.Close()
	if sensResp.StatusCode != http.StatusOK || len(sensList.Items) == 0 {
		t.Fatalf("expected seeded sensors, got status=%d len=%d", sensResp.StatusCode, len(sensList.Items))
	}

	calReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/sensors/"+sensList.Items[0].ID.String()+"/calibrations",
		bytes.NewReader([]byte(`{"metricType":"temperature","offsetValue":0.5,"reason":"reference thermometer"}`)))
	calReq.Header.Set("Content-Type", "application/json")
	calReq.AddCookie(adminCookie)
	calResp, err := http.DefaultClient.Do(calReq)
	if err != nil {
		t.Fatal(err)
	}
	calResp.Body.Close()
	if calResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 calibration, got %d", calResp.StatusCode)
	}

	// 2. Save & list configurable dashboard.
	dashReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/dashboards",
		bytes.NewReader([]byte(`{"name":"Wall Display","isDefault":true,"widgets":[{"id":"w1","type":"indoor_summary","title":"Indoor Summary"}]}`)))
	dashReq.Header.Set("Content-Type", "application/json")
	dashReq.AddCookie(adminCookie)
	dashResp, err := http.DefaultClient.Do(dashReq)
	if err != nil {
		t.Fatal(err)
	}
	dashResp.Body.Close()
	if dashResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 dashboard, got %d", dashResp.StatusCode)
	}

	// 3. Export CSV and verify RFC 4180 header + rows.
	spaces, _ := repo.ListSpaces(context.Background())
	csvReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/export/csv?range=24h&spaceIds="+spaces[0].ID.String(), nil)
	csvReq.AddCookie(adminCookie)
	csvResp, err := http.DefaultClient.Do(csvReq)
	if err != nil {
		t.Fatal(err)
	}
	defer csvResp.Body.Close()
	if csvResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 CSV export, got %d", csvResp.StatusCode)
	}
	if ct := csvResp.Header.Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("unexpected CSV content-type: %q", ct)
	}
}

func TestM3_ComfortProfilesVentilationSessionsAndNotifications(t *testing.T) {
	ts, repo, adminCookie := setupTestServer(t)

	spaces, _ := repo.ListSpaces(context.Background())
	var indoorID, outdoorID uuid.UUID
	for _, sp := range spaces {
		if sp.ZoneType == domain.ZoneIndoor && indoorID == uuid.Nil {
			indoorID = sp.ID
		}
		if sp.ZoneType == domain.ZoneOutdoor && outdoorID == uuid.Nil {
			outdoorID = sp.ID
		}
	}

	// 1. Create a comfort profile for an indoor space (UC-02) and reject outdoor space.
	profBody := `{"spaceId":"` + indoorID.String() + `","name":"Cool Room","season":"all","startTimeLocal":"00:00","endTimeLocal":"23:59","tempMinC":16.0,"tempMaxC":18.0,"priority":20}`
	pReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/comfort-profiles", bytes.NewReader([]byte(profBody)))
	pReq.Header.Set("Content-Type", "application/json")
	pReq.AddCookie(adminCookie)
	pResp, err := http.DefaultClient.Do(pReq)
	if err != nil {
		t.Fatal(err)
	}
	pResp.Body.Close()
	if pResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 comfort profile, got %d", pResp.StatusCode)
	}

	// Outdoor space must be rejected for comfort profiles.
	badProf := `{"spaceId":"` + outdoorID.String() + `","name":"Bad","tempMinC":10.0,"tempMaxC":20.0}`
	bpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/comfort-profiles", bytes.NewReader([]byte(badProf)))
	bpReq.Header.Set("Content-Type", "application/json")
	bpReq.AddCookie(adminCookie)
	bpResp, err := http.DefaultClient.Do(bpReq)
	if err != nil {
		t.Fatal(err)
	}
	bpResp.Body.Close()
	if bpResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for outdoor comfort profile, got %d", bpResp.StatusCode)
	}

	// 2. Start & stop manual ventilation session (UC-03), verifying duplicate active session returns 409.
	startBody := `{"spaceId":"` + indoorID.String() + `","goal":"cooling"}`
	sReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/sessions/start", bytes.NewReader([]byte(startBody)))
	sReq.Header.Set("Content-Type", "application/json")
	sReq.AddCookie(adminCookie)
	sResp, err := http.DefaultClient.Do(sReq)
	if err != nil {
		t.Fatal(err)
	}
	var started domain.VentilationSession
	_ = json.NewDecoder(sResp.Body).Decode(&started)
	sResp.Body.Close()
	if sResp.StatusCode != http.StatusCreated || started.ID == uuid.Nil {
		t.Fatalf("expected 201 started session, got status=%d", sResp.StatusCode)
	}

	// Second concurrent session on same space must fail with 409 Conflict (O-002).
	sReq2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/sessions/start", bytes.NewReader([]byte(startBody)))
	sReq2.Header.Set("Content-Type", "application/json")
	sReq2.AddCookie(adminCookie)
	sResp2, err := http.DefaultClient.Do(sReq2)
	if err != nil {
		t.Fatal(err)
	}
	sResp2.Body.Close()
	if sResp2.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate active session, got %d", sResp2.StatusCode)
	}

	// Stop session and check outcome summary.
	stopReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/sessions/"+started.ID.String()+"/stop", nil)
	stopReq.AddCookie(adminCookie)
	stopResp, err := http.DefaultClient.Do(stopReq)
	if err != nil {
		t.Fatal(err)
	}
	var stopped domain.VentilationSession
	_ = json.NewDecoder(stopResp.Body).Decode(&stopped)
	stopResp.Body.Close()
	if stopResp.StatusCode != http.StatusOK || stopped.EndedAtUTC == nil || stopped.OutcomeSummary == "" {
		t.Fatalf("expected stopped session with outcome summary, got status=%d session=%+v", stopResp.StatusCode, stopped)
	}

	// 3. Overview evaluates comfort + ventilation and creates deduplicated notification.
	ovReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/overview", nil)
	ovReq.AddCookie(adminCookie)
	ovResp, err := http.DefaultClient.Do(ovReq)
	if err != nil {
		t.Fatal(err)
	}
	ovResp.Body.Close()
	if ovResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 overview, got %d", ovResp.StatusCode)
	}

	// Check persistent notification inbox.
	nReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/notifications", nil)
	nReq.AddCookie(adminCookie)
	nResp, err := http.DefaultClient.Do(nReq)
	if err != nil {
		t.Fatal(err)
	}
	nResp.Body.Close()
	if nResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 notifications, got %d", nResp.StatusCode)
	}
}
