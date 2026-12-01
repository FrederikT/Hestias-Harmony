package weather_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/weather"
)

func TestOpenMeteoSkipsNullValuesAndServiceDegradesWithBackoff(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool

	nowHour := time.Now().UTC().Truncate(time.Hour)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{
			"hourly": {
				"time": ["` + nowHour.Format("2006-01-02T15:04") + `", "` + nowHour.Add(time.Hour).Format("2006-01-02T15:04") + `"],
				"temperature_2m": [null, 18.5],
				"relative_humidity_2m": [null, 62.0]
			}
		}`))
	}))
	defer ts.Close()

	lat, lon := 51.0, 10.0
	prov := &weather.OpenMeteoProvider{BaseURL: ts.URL, Client: ts.Client()}
	svc := weather.NewService(prov, &lat, &lon, 10*time.Millisecond)

	// First call succeeds and skips the null hour (only 18.5 °C kept).
	snap := svc.GetForecast(context.Background())
	if snap.Status != weather.StatusOK || len(snap.Hourly) != 1 || snap.Hourly[0].TemperatureC != 18.5 {
		t.Fatalf("unexpected open-meteo snapshot: %+v", snap)
	}

	// Expire cache and simulate outage -> must return stale cached forecast + honor failure backoff!
	time.Sleep(15 * time.Millisecond)
	fail.Store(true)
	stale1 := svc.GetForecast(context.Background())
	if stale1.Status != weather.StatusStale || len(stale1.Hourly) != 1 {
		t.Fatalf("expected stale fallback, got %+v", stale1)
	}
	callsAfterFail := calls.Load()

	// Second call during failure cooldown must NOT hit upstream again.
	stale2 := svc.GetForecast(context.Background())
	if stale2.Status != weather.StatusStale || calls.Load() != callsAfterFail {
		t.Fatalf("expected failure backoff to skip upstream call, calls=%d vs %d", calls.Load(), callsAfterFail)
	}
}
