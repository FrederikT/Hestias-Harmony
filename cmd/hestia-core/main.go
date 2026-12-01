package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/api"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/config"
	"github.com/hestias-harmony/hestias-harmony/internal/ingest"
	"github.com/hestias-harmony/hestias-harmony/internal/outbound"
	"github.com/hestias-harmony/hestias-harmony/internal/push"
	"github.com/hestias-harmony/hestias-harmony/internal/reports"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
	"github.com/hestias-harmony/hestias-harmony/internal/synthetic"
	"github.com/hestias-harmony/hestias-harmony/internal/weather"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load configuration", "err", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	if cfg.DatabaseURL == "" {
		logger.Error("HESTIA_DATABASE_URL must be set")
		os.Exit(1)
	}
	if !cfg.CookieSecure && !cfg.SyntheticDemo {
		logger.Warn("HESTIA_COOKIE_SECURE is false in non-demo mode; enable TLS and HESTIA_COOKIE_SECURE=true in production")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pgRepo, err := storage.NewPostgresRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "err", err)
		os.Exit(1)
	}
	defer pgRepo.Close()

	if err := pgRepo.Migrate(ctx); err != nil {
		logger.Error("failed to apply database migrations", "err", err)
		os.Exit(1)
	}

	if err := bootstrapAdmin(ctx, pgRepo, cfg, logger); err != nil {
		logger.Error("failed to bootstrap admin user", "err", err)
		os.Exit(1)
	}

	var bgWG sync.WaitGroup

	// Daily rolling partition, hourly rollup/retention, and automated monthly report maintenance (NFR-008, FR-046).
	reportSvc := reports.NewService(pgRepo, cfg.StaleThreshold)
	bgWG.Add(1)
	go func() {
		defer bgWG.Done()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if err := pgRepo.EnsurePartitions(ctx, now); err != nil {
					logger.Error("rolling partition maintenance failed", "err", err)
				}
				if err := pgRepo.RunHourlyRollupAndRetention(ctx, now); err != nil {
					logger.Error("hourly rollup/retention maintenance failed", "err", err)
				}
				if err := reportSvc.EnsurePreviousMonthReport(ctx, now, cfg.Location); err != nil {
					logger.Error("automated monthly report generation failed", "err", err)
				}
			}
		}
	}()

	var forwarder outbound.ClimateForwarder = outbound.NoopForwarder{}
	var sentinelStop context.CancelFunc
	var sentinelWG sync.WaitGroup
	if cfg.SentinelEnabled {
		sf, err := outbound.NewSentinelForwarder(outbound.SentinelConfig{
			Enabled:           true,
			BaseURL:           cfg.SentinelURL,
			APIKey:            cfg.SentinelAPIKey,
			SourceSystem:      cfg.SentinelSourceSystem,
			AllowInsecureHTTP: cfg.SentinelAllowInsecureHTTP,
			Logger:            logger,
		})
		if err != nil {
			logger.Error("invalid Persephone's Sentinel outbound configuration", "err", err)
			os.Exit(1)
		}
		forwarder = sf
		var forwarderCtx context.Context
		forwarderCtx, sentinelStop = context.WithCancel(context.Background())
		sentinelWG.Add(1)
		go func() {
			defer sentinelWG.Done()
			sf.Run(forwarderCtx)
		}()
		logger.Info("optional Persephone's Sentinel outbound forwarder enabled", "sourceSystem", cfg.SentinelSourceSystem)
	}

	sseHub := api.NewSSEHub()
	ingestSvc := ingest.NewService(pgRepo, sseHub, forwarder)

	if cfg.SyntheticDemo {
		gen := synthetic.NewGenerator(pgRepo, ingestSvc, logger)
		if err := gen.SeedIfEmpty(ctx); err != nil {
			logger.Error("failed to seed synthetic demo data", "err", err)
			os.Exit(1)
		}
		bgWG.Add(1)
		go func() {
			defer bgWG.Done()
			gen.Run(ctx, cfg.SyntheticInterval)
		}()
	}

	srv := api.NewServer(cfg, pgRepo, ingestSvc, sseHub, logger)
	srv.SetForwarder(forwarder)
	if cfg.VAPIDPublicKey != "" || cfg.VAPIDPrivateKey != "" {
		disp, err := push.NewDispatcher(push.Config{
			PublicKey:  cfg.VAPIDPublicKey,
			PrivateKey: cfg.VAPIDPrivateKey,
			Subject:    cfg.VAPIDSubject,
			Logger:     logger,
		}, pgRepo)
		if err != nil {
			logger.Error("invalid VAPID Web Push configuration", "err", err)
			os.Exit(1)
		}
		srv.SetPushDispatcher(disp)
		bgWG.Add(1)
		go func() {
			defer bgWG.Done()
			disp.Run(ctx)
		}()
		logger.Info("VAPID Web Push delivery enabled")
	}
	if cfg.WeatherLat != nil && cfg.WeatherLon != nil && cfg.WeatherProvider != "none" {
		var prov weather.Provider
		switch cfg.WeatherProvider {
		case "brightsky", "brightsky-dwd":
			prov = &weather.BrightSkyProvider{}
		default:
			prov = &weather.OpenMeteoProvider{}
		}
		srv.SetWeatherService(weather.NewService(prov, cfg.WeatherLat, cfg.WeatherLon, 45*time.Minute))
	}
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("hestia-core listening", "addr", cfg.HTTPAddr, "syntheticDemo", cfg.SyntheticDemo)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	bgWG.Wait()
	if sentinelStop != nil {
		sentinelStop()
		sentinelWG.Wait()
	}
	logger.Info("hestia-core stopped cleanly")
}

func bootstrapAdmin(ctx context.Context, repo storage.Repository, cfg config.Config, logger *slog.Logger) error {
	count, err := repo.CountUsers(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if cfg.BootstrapAdminPassword == "" {
		return errors.New("no users exist; set HESTIA_BOOTSTRAP_ADMIN_PASSWORD (min 8 chars) to initialize admin account")
	}
	hash, err := auth.HashPassword(cfg.BootstrapAdminPassword)
	if err != nil {
		return err
	}
	if err := repo.CreateUser(ctx, auth.User{
		ID:           uuid.New(),
		Username:     cfg.BootstrapAdminUsername,
		PasswordHash: hash,
		Role:         auth.RoleAdmin,
		CreatedAtUTC: time.Now().UTC(),
	}); err != nil {
		return err
	}
	logger.Info("bootstrapped initial admin user", "username", cfg.BootstrapAdminUsername)
	return nil
}
