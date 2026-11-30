package config

import (
	"fmt"
	"log/slog"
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

	return Config{
		HTTPAddr:               envOrDefault("HESTIA_HTTP_ADDR", ":8080"),
		LogLevel:               logLevel,
		DatabaseURL:            strings.TrimSpace(os.Getenv("HESTIA_DATABASE_URL")),
		Timezone:               tz,
		Location:               loc,
		CookieSecure:           cookieSecure,
		BootstrapAdminUsername: envOrDefault("HESTIA_BOOTSTRAP_ADMIN_USERNAME", "admin"),
		BootstrapAdminPassword: strings.TrimSpace(os.Getenv("HESTIA_BOOTSTRAP_ADMIN_PASSWORD")),
		SyntheticDemo:          syntheticDemo,
		SyntheticInterval:      time.Duration(syntheticSec) * time.Second,
		StaleThreshold:         time.Duration(staleMin) * time.Minute,
		SessionTTL:             7 * 24 * time.Hour,
		CORSAllowedOrigin:      strings.TrimSpace(os.Getenv("HESTIA_CORS_ALLOWED_ORIGIN")),
	}, nil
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
