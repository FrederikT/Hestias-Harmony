package storage

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("duplicate record")
	ErrConflict  = errors.New("conflict")
)

// Repository defines the persistence boundary for Hestia Core.
// Production uses PostgreSQL 18; tests may use the deterministic in-memory store.
type Repository interface {
	Ping(ctx context.Context) error

	// Users & Auth
	CountUsers(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, user auth.User) error
	GetUserByUsername(ctx context.Context, username string) (auth.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (auth.User, error)
	CreateSession(ctx context.Context, session auth.Session) error
	GetSession(ctx context.Context, tokenHash string) (auth.Session, error)
	DeleteSession(ctx context.Context, tokenHash string) error

	// Collector & Kiosk Tokens
	CreateCollectorToken(ctx context.Context, token auth.CollectorToken) error
	ListCollectorTokens(ctx context.Context) ([]auth.CollectorToken, error)
	GetActiveCollectorTokenByHash(ctx context.Context, tokenHash string) (auth.CollectorToken, error)
	RevokeCollectorToken(ctx context.Context, id uuid.UUID, revokedAt time.Time) error
	TouchCollectorToken(ctx context.Context, id uuid.UUID, usedAt time.Time) error

	CreateKioskToken(ctx context.Context, token auth.KioskToken) error
	ListKioskTokens(ctx context.Context) ([]auth.KioskToken, error)
	GetActiveKioskTokenByHash(ctx context.Context, tokenHash string) (auth.KioskToken, error)
	RevokeKioskToken(ctx context.Context, id uuid.UUID, revokedAt time.Time) error
	TouchKioskToken(ctx context.Context, id uuid.UUID, usedAt time.Time) error

	// Spaces & Sensors
	CreateSpace(ctx context.Context, space domain.Space) error
	ListSpaces(ctx context.Context) ([]domain.Space, error)
	GetSpace(ctx context.Context, id uuid.UUID) (domain.Space, error)
	UpdateSpace(ctx context.Context, space domain.Space) error
	DeleteSpace(ctx context.Context, id uuid.UUID) error

	UpsertSensor(ctx context.Context, sensor domain.Sensor) (domain.Sensor, error)
	ListSensors(ctx context.Context) ([]domain.Sensor, error)
	ListSensorsBySpace(ctx context.Context, spaceID uuid.UUID) ([]domain.Sensor, error)
	UpdateSensorAssignment(ctx context.Context, sensorID uuid.UUID, spaceID *uuid.UUID, displayName string) (domain.Sensor, error)
	UpdateSensorForwarding(ctx context.Context, sensorID uuid.UUID, enabled bool, externalDeviceID *string) (domain.Sensor, error)
	CreateCalibration(ctx context.Context, cal domain.SensorCalibration) error
	ListCalibrations(ctx context.Context, sensorID uuid.UUID) ([]domain.SensorCalibration, error)
	GetActiveCalibration(ctx context.Context, sensorID uuid.UUID, metric domain.MetricType, atUTC time.Time) (*domain.SensorCalibration, error)

	// Configurable Dashboards (FR-012, FR-013)
	ListDashboards(ctx context.Context) ([]domain.Dashboard, error)
	UpsertDashboard(ctx context.Context, d domain.Dashboard) error
	DeleteDashboard(ctx context.Context, id uuid.UUID) error

	// Comfort Profiles (FR-016..019)
	ListComfortProfiles(ctx context.Context, spaceID *uuid.UUID) ([]domain.ComfortProfile, error)
	UpsertComfortProfile(ctx context.Context, p domain.ComfortProfile) error
	DeleteComfortProfile(ctx context.Context, id uuid.UUID) error

	// Ventilation Sessions (FR-027..030)
	StartVentilationSession(ctx context.Context, s domain.VentilationSession) error
	GetActiveVentilationSession(ctx context.Context, spaceID uuid.UUID) (*domain.VentilationSession, error)
	GetVentilationSession(ctx context.Context, id uuid.UUID) (domain.VentilationSession, error)
	UpdateVentilationSession(ctx context.Context, s domain.VentilationSession) error
	ListVentilationSessions(ctx context.Context, spaceID *uuid.UUID, limit int) ([]domain.VentilationSession, error)

	// Notifications & Push Subscriptions (FR-040..043)
	CreateNotificationIfNotRecent(ctx context.Context, n domain.Notification, cooldown time.Duration) (bool, error)
	ListNotifications(ctx context.Context, limit int) ([]domain.Notification, error)
	MarkNotificationRead(ctx context.Context, id uuid.UUID, readAt time.Time) error
	SavePushSubscription(ctx context.Context, sub domain.PushSubscription) error
	ListPushSubscriptions(ctx context.Context) ([]domain.PushSubscription, error)
	DeletePushSubscription(ctx context.Context, userID uuid.UUID, endpoint string) error

	// Monthly Reports & Retention (FR-035, FR-046, FR-047)
	SaveMonthlyReport(ctx context.Context, r domain.MonthlyReport) error
	GetMonthlyReport(ctx context.Context, year, month int) (domain.MonthlyReport, error)
	ListMonthlyReports(ctx context.Context, limit int) ([]domain.MonthlyReport, error)
	GetRetentionSettings(ctx context.Context) (domain.RetentionSettings, error)
	UpdateRetentionSettings(ctx context.Context, s domain.RetentionSettings) error
	RunHourlyRollupAndRetention(ctx context.Context, nowUTC time.Time) error

	// Observations
	InsertObservationIdempotent(ctx context.Context, obs domain.Observation) (inserted bool, err error)
	GetLatestObservationsBySpace(ctx context.Context, spaceID uuid.UUID) ([]domain.Observation, error)
	GetAllLatestObservations(ctx context.Context) (map[uuid.UUID][]domain.Observation, error)
	GetHistory(ctx context.Context, spaceID uuid.UUID, metric domain.MetricType, fromUTC, toUTC time.Time) ([]domain.Observation, error)
}
