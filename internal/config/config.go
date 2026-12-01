package config

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration loaded exclusively from environment variables.
type Config struct {
	HTTPAddr               string
	LogLevel               slog.Level
	DatabaseURL            string
	Timezone               string
	Location               *time.Location
	CookieSecure           bool
	BootstrapAdminUsername string
	BootstrapAdminPassword string
	SyntheticDemo          bool
	SyntheticInterval      time.Duration
	StaleThreshold         time.Duration
	SessionTTL             time.Duration
	CORSAllowedOrigin      string
	WeatherProvider           string
	WeatherLat                *float64
	WeatherLon                *float64
	SentinelEnabled           bool
	SentinelURL               string
	SentinelAPIKey            string
	SentinelSourceSystem      string
	SentinelAllowInsecureHTTP bool
	VAPIDPublicKey            string
	VAPIDPrivateKey           string
	VAPIDSubject              string
}

// Load parses configuration from environment variables with fail-fast validation.
func Load() (Config, error) {
	tz := envOrDefault("HESTIA_TIMEZONE", "UTC")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return Config{}, fmt.Errorf("invalid HESTIA_TIMEZONE %q: %w", tz, err)
	}

	logLevel, err := parseLogLevel(envOrDefault("HESTIA_LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}

	cookieSecure, err := envBoolOrDefault("HESTIA_COOKIE_SECURE", true)
	if err != nil {
		return Config{}, fmt.Errorf("invalid HESTIA_COOKIE_SECURE: %w", err)
	}

	syntheticDemo, err := envBoolOrDefault("HESTIA_SYNTHETIC_DEMO", false)
	if err != nil {
		return Config{}, fmt.Errorf("invalid HESTIA_SYNTHETIC_DEMO: %w", err)
	}

	syntheticSec, err := envIntOrDefault("HESTIA_SYNTHETIC_INTERVAL_SECONDS", 15)
	if err != nil || syntheticSec < 2 {
		return Config{}, fmt.Errorf("HESTIA_SYNTHETIC_INTERVAL_SECONDS must be an integer >= 2")
	}

	staleMin, err := envIntOrDefault("HESTIA_STALE_THRESHOLD_MINUTES", 90)
	if err != nil || staleMin < 1 {
		return Config{}, fmt.Errorf("HESTIA_STALE_THRESHOLD_MINUTES must be an integer >= 1")
	}

	weatherLat, err := envOptionalFloat("HESTIA_WEATHER_LAT", -90, 90)
	if err != nil {
		return Config{}, err
	}
	weatherLon, err := envOptionalFloat("HESTIA_WEATHER_LON", -180, 180)
	if err != nil {
		return Config{}, err
	}

	weatherProvider := strings.ToLower(envOrDefault("HESTIA_WEATHER_PROVIDER", "open-meteo"))
	switch weatherProvider {
	case "open-meteo", "brightsky", "brightsky-dwd", "none":
	default:
		return Config{}, fmt.Errorf("invalid HESTIA_WEATHER_PROVIDER %q (use open-meteo, brightsky, or none)", weatherProvider)
	}

	sentinelEnabled, err := envBoolOrDefault("HESTIA_SENTINEL_ENABLED", false)
	if err != nil {
		return Config{}, fmt.Errorf("invalid HESTIA_SENTINEL_ENABLED: %w", err)
	}
	sentinelAllowInsecure, err := envBoolOrDefault("HESTIA_SENTINEL_ALLOW_INSECURE_HTTP", false)
	if err != nil {
		return Config{}, fmt.Errorf("invalid HESTIA_SENTINEL_ALLOW_INSECURE_HTTP: %w", err)
	}

	return Config{
		HTTPAddr:                  envOrDefault("HESTIA_HTTP_ADDR", ":8080"),
		LogLevel:                  logLevel,
		DatabaseURL:               strings.TrimSpace(os.Getenv("HESTIA_DATABASE_URL")),
		Timezone:                  tz,
		Location:                  loc,
		CookieSecure:              cookieSecure,
		BootstrapAdminUsername:    envOrDefault("HESTIA_BOOTSTRAP_ADMIN_USERNAME", "admin"),
		BootstrapAdminPassword:    strings.TrimSpace(os.Getenv("HESTIA_BOOTSTRAP_ADMIN_PASSWORD")),
		SyntheticDemo:             syntheticDemo,
		SyntheticInterval:         time.Duration(syntheticSec) * time.Second,
		StaleThreshold:            time.Duration(staleMin) * time.Minute,
		SessionTTL:                7 * 24 * time.Hour,
		CORSAllowedOrigin:         strings.TrimSpace(os.Getenv("HESTIA_CORS_ALLOWED_ORIGIN")),
		WeatherProvider:           weatherProvider,
		WeatherLat:                weatherLat,
		WeatherLon:                weatherLon,
		SentinelEnabled:           sentinelEnabled,
		SentinelURL:               strings.TrimSpace(os.Getenv("HESTIA_SENTINEL_URL")),
		SentinelAPIKey:            strings.TrimSpace(os.Getenv("HESTIA_SENTINEL_API_KEY")),
		SentinelSourceSystem:      envOrDefault("HESTIA_SENTINEL_SOURCE_SYSTEM", "hestias-harmony"),
		SentinelAllowInsecureHTTP: sentinelAllowInsecure,
		VAPIDPublicKey:            strings.TrimSpace(os.Getenv("HESTIA_VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:           strings.TrimSpace(os.Getenv("HESTIA_VAPID_PRIVATE_KEY")),
		VAPIDSubject:              strings.TrimSpace(os.Getenv("HESTIA_VAPID_SUBJECT")),
	}, nil
}

func envOptionalFloat(key string, minV, maxV float64) (*float64, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return nil, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < minV || f > maxV {
		return nil, fmt.Errorf("invalid %s: must be finite within %.0f..%.0f", key, minV, maxV)
	}
	return &f, nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info", "":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("invalid HESTIA_LOG_LEVEL %q (use debug, info, warn, error)", raw)
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBoolOrDefault(key string, fallback bool) (bool, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	return strconv.ParseBool(v)
}

func envIntOrDefault(key string, fallback int) (int, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	return strconv.Atoi(v)
}
