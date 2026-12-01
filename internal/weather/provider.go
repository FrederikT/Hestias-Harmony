package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

const (
	maxWeatherResponseBytes = 1 << 20 // 1 MiB safety cap
	defaultFailureCooldown  = 3 * time.Minute
)

type Status string

const (
	StatusOK           Status = "ok"
	StatusStale        Status = "stale"
	StatusUnavailable  Status = "unavailable"
	StatusUnconfigured Status = "unconfigured"
)

type HourlyPoint struct {
	TimeUTC             time.Time           `json:"timeUtc"`
	TemperatureC        float64             `json:"temperatureC"`
	RelativeHumidityPct *float64            `json:"relativeHumidityPct,omitempty"`
	EvidenceType        domain.EvidenceType `json:"evidenceType"`
}

type ForecastSnapshot struct {
	Provider      string        `json:"provider"`
	Status        Status        `json:"status"`
	FetchedAtUTC  *time.Time    `json:"fetchedAtUtc,omitempty"`
	CurrentTempC  *float64      `json:"currentTempC,omitempty"`
	CurrentRHPct  *float64      `json:"currentRhPct,omitempty"`
	Hourly        []HourlyPoint `json:"hourly"`
	StatusMessage string        `json:"statusMessage,omitempty"`
}

// Provider fetches external weather forecasts from an allowlisted open weather API (FR-044).
type Provider interface {
	Name() string
	FetchForecast(ctx context.Context, lat, lon float64) (ForecastSnapshot, error)
}

func newHardenedClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// OpenMeteoProvider fetches hourly forecasts from Open-Meteo (DWD ICON / ECMWF, no API key).
type OpenMeteoProvider struct {
	BaseURL string
	Client  *http.Client
}

func (p *OpenMeteoProvider) Name() string { return "open-meteo" }

func (p *OpenMeteoProvider) FetchForecast(ctx context.Context, lat, lon float64) (ForecastSnapshot, error) {
	base := p.BaseURL
	if base == "" {
		base = "https://api.open-meteo.com/v1/forecast"
	}
	client := p.Client
	if client == nil {
		client = newHardenedClient()
	}

	u := fmt.Sprintf("%s?latitude=%.4f&longitude=%.4f&hourly=temperature_2m,relative_humidity_2m&forecast_days=2&timezone=UTC", base, lat, lon)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ForecastSnapshot{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return ForecastSnapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ForecastSnapshot{}, fmt.Errorf("open-meteo returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Hourly struct {
			Time     []string   `json:"time"`
			Temp     []*float64 `json:"temperature_2m"`
			Humidity []*float64 `json:"relative_humidity_2m"`
		} `json:"hourly"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxWeatherResponseBytes)).Decode(&payload); err != nil {
		return ForecastSnapshot{}, err
	}

	now := time.Now().UTC()
	points := make([]HourlyPoint, 0, len(payload.Hourly.Time))
	for i, tsRaw := range payload.Hourly.Time {
		if i >= len(payload.Hourly.Temp) || payload.Hourly.Temp[i] == nil {
			continue
		}
		ts, err := time.Parse("2006-01-02T15:04", tsRaw)
		if err != nil {
			continue
		}
		var rh *float64
		if i < len(payload.Hourly.Humidity) && payload.Hourly.Humidity[i] != nil {
			v := *payload.Hourly.Humidity[i]
			rh = &v
		}
		points = append(points, HourlyPoint{
			TimeUTC:             ts.UTC(),
			TemperatureC:        *payload.Hourly.Temp[i],
			RelativeHumidityPct: rh,
			EvidenceType:        domain.EvidenceForecast,
		})
	}
	if len(points) == 0 {
		return ForecastSnapshot{}, errors.New("open-meteo returned empty hourly forecast")
	}

	curT, curRH := nearestCurrent(points, now)
	return ForecastSnapshot{
		Provider:     p.Name(),
		Status:       StatusOK,
		FetchedAtUTC: &now,
		CurrentTempC: curT,
		CurrentRHPct: curRH,
		Hourly:       points,
	}, nil
}

// BrightSkyProvider fetches DWD Open Data forecasts via api.brightsky.dev (Germany/DACH).
type BrightSkyProvider struct {
	BaseURL string
	Client  *http.Client
}

func (p *BrightSkyProvider) Name() string { return "brightsky-dwd" }

func (p *BrightSkyProvider) FetchForecast(ctx context.Context, lat, lon float64) (ForecastSnapshot, error) {
	base := p.BaseURL
	if base == "" {
		base = "https://api.brightsky.dev/weather"
	}
	client := p.Client
	if client == nil {
		client = newHardenedClient()
	}

	now := time.Now().UTC()
	dateStr := now.Format("2006-01-02")
	lastDate := now.Add(36 * time.Hour).Format("2006-01-02")
	u := fmt.Sprintf("%s?lat=%.4f&lon=%.4f&date=%s&last_date=%s", base, lat, lon, dateStr, lastDate)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ForecastSnapshot{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return ForecastSnapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ForecastSnapshot{}, fmt.Errorf("brightsky returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Weather []struct {
			Timestamp        string   `json:"timestamp"`
			Temperature      *float64 `json:"temperature"`
			RelativeHumidity *float64 `json:"relative_humidity"`
		} `json:"weather"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxWeatherResponseBytes)).Decode(&payload); err != nil {
		return ForecastSnapshot{}, err
	}

	points := make([]HourlyPoint, 0, len(payload.Weather))
	for _, w := range payload.Weather {
		if w.Temperature == nil {
			continue
		}
		ts, err := time.Parse(time.RFC3339, w.Timestamp)
		if err != nil {
			continue
		}
		points = append(points, HourlyPoint{
			TimeUTC:             ts.UTC(),
			TemperatureC:        *w.Temperature,
			RelativeHumidityPct: w.RelativeHumidity,
			EvidenceType:        domain.EvidenceForecast,
		})
	}
	if len(points) == 0 {
		return ForecastSnapshot{}, errors.New("brightsky returned empty weather forecast")
	}

	curT, curRH := nearestCurrent(points, now)
	return ForecastSnapshot{
		Provider:     p.Name(),
		Status:       StatusOK,
		FetchedAtUTC: &now,
		CurrentTempC: curT,
		CurrentRHPct: curRH,
		Hourly:       points,
	}, nil
}

// Service caches weather forecasts with single-flight refresh, failure backoff, and
// graceful degradation when offline or unconfigured (FR-045, NFR-009).
type Service struct {
	provider        Provider
	lat             *float64
	lon             *float64
	cacheTTL        time.Duration
	failureCooldown time.Duration

	refreshMu    sync.Mutex
	mu           sync.RWMutex
	lastSnap     *ForecastSnapshot
	lastFailedAt *time.Time
}

func NewService(provider Provider, lat, lon *float64, cacheTTL time.Duration) *Service {
	if cacheTTL <= 0 {
		cacheTTL = 45 * time.Minute
	}
	return &Service{
		provider:        provider,
		lat:             lat,
		lon:             lon,
		cacheTTL:        cacheTTL,
		failureCooldown: defaultFailureCooldown,
	}
}

// GetForecast returns fresh cached weather, coalesces refreshes via refreshMu, respects
// failure backoff so outages never stall local analytics, and degrades cleanly.
func (s *Service) GetForecast(ctx context.Context) ForecastSnapshot {
	if s.provider == nil || s.lat == nil || s.lon == nil {
		return ForecastSnapshot{
			Provider:      "none",
			Status:        StatusUnconfigured,
			Hourly:        []HourlyPoint{},
			StatusMessage: "External weather provider is not configured; local sensors remain fully operational.",
		}
	}

	now := time.Now().UTC()
	if snap, ok := s.tryServeCached(now); ok {
		return snap
	}

	// Coalesce concurrent upstream fetches and re-check cache under lock.
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	now = time.Now().UTC()
	if snap, ok := s.tryServeCached(now); ok {
		return snap
	}

	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	snap, err := s.provider.FetchForecast(fetchCtx, *s.lat, *s.lon)
	if err != nil {
		failTime := time.Now().UTC()
		s.mu.Lock()
		s.lastFailedAt = &failTime
		cached := s.lastSnap
		s.mu.Unlock()
		return s.degradedSnapshot(cached, failTime)
	}

	s.mu.Lock()
	s.lastSnap = &snap
	s.lastFailedAt = nil
	s.mu.Unlock()
	return cloneSnapshot(snap)
}

func (s *Service) tryServeCached(now time.Time) (ForecastSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.lastSnap != nil && s.lastSnap.FetchedAtUTC != nil && now.Sub(*s.lastSnap.FetchedAtUTC) < s.cacheTTL {
		return cloneSnapshot(*s.lastSnap), true
	}
	if s.lastFailedAt != nil && now.Sub(*s.lastFailedAt) < s.failureCooldown {
		return s.degradedSnapshot(s.lastSnap, now), true
	}
	return ForecastSnapshot{}, false
}

func (s *Service) degradedSnapshot(cached *ForecastSnapshot, now time.Time) ForecastSnapshot {
	if cached != nil {
		degraded := cloneSnapshot(*cached)
		degraded.Status = StatusStale
		degraded.CurrentTempC, degraded.CurrentRHPct = nearestCurrent(degraded.Hourly, now)
		degraded.StatusMessage = "Weather API currently unreachable; showing cached forecast."
		return degraded
	}
	return ForecastSnapshot{
		Provider:      s.provider.Name(),
		Status:        StatusUnavailable,
		Hourly:        []HourlyPoint{},
		StatusMessage: "External weather API is unreachable; local sensor analysis continues unaffected.",
	}
}

func cloneSnapshot(in ForecastSnapshot) ForecastSnapshot {
	out := in
	out.Hourly = make([]HourlyPoint, len(in.Hourly))
	copy(out.Hourly, in.Hourly)
	return out
}

func nearestCurrent(points []HourlyPoint, now time.Time) (*float64, *float64) {
	if len(points) == 0 {
		return nil, nil
	}
	bestIdx := 0
	bestDiff := absDur(points[0].TimeUTC.Sub(now))
	for i := 1; i < len(points); i++ {
		d := absDur(points[i].TimeUTC.Sub(now))
		if d < bestDiff {
			bestDiff = d
			bestIdx = i
		}
	}
	if bestDiff > 90*time.Minute {
		return nil, nil
	}
	t := points[bestIdx].TemperatureC
	return &t, points[bestIdx].RelativeHumidityPct
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
