package storage

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/auth"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

// MemoryRepository is a thread-safe in-memory Repository for unit and HTTP E2E tests.
type MemoryRepository struct {
	mu              sync.RWMutex
	users           map[uuid.UUID]auth.User
	usersByName     map[string]uuid.UUID
	sessions        map[string]auth.Session
	collectorTokens map[uuid.UUID]auth.CollectorToken
	kioskTokens     map[uuid.UUID]auth.KioskToken
	spaces          map[uuid.UUID]domain.Space
	sensors         map[uuid.UUID]domain.Sensor
	sensorsByExt    map[string]uuid.UUID
	calibrations        []domain.SensorCalibration
	dashboards          map[uuid.UUID]domain.Dashboard
	profiles            map[uuid.UUID]domain.ComfortProfile
	ventilationSessions map[uuid.UUID]domain.VentilationSession
	notifications       []domain.Notification
	pushSubs            map[string]domain.PushSubscription
	monthlyReports      map[string]domain.MonthlyReport
	retention           domain.RetentionSettings
	observations        []domain.Observation
	dedupExternal   map[string]struct{}
	dedupSensorTime map[string]struct{}
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		users:           make(map[uuid.UUID]auth.User),
		usersByName:     make(map[string]uuid.UUID),
		sessions:        make(map[string]auth.Session),
		collectorTokens: make(map[uuid.UUID]auth.CollectorToken),
		kioskTokens:     make(map[uuid.UUID]auth.KioskToken),
		spaces:          make(map[uuid.UUID]domain.Space),
		sensors:         make(map[uuid.UUID]domain.Sensor),
		sensorsByExt:    make(map[string]uuid.UUID),
		dashboards:          make(map[uuid.UUID]domain.Dashboard),
		profiles:            make(map[uuid.UUID]domain.ComfortProfile),
		ventilationSessions: make(map[uuid.UUID]domain.VentilationSession),
		pushSubs:            make(map[string]domain.PushSubscription),
		monthlyReports:      make(map[string]domain.MonthlyReport),
		retention:           domain.RetentionSettings{RawRetentionDays: 730, RollupRetentionDays: 3650, UpdatedAtUTC: time.Now().UTC()},
		dedupExternal:   make(map[string]struct{}),
		dedupSensorTime: make(map[string]struct{}),
	}
}

func (m *MemoryRepository) Ping(_ context.Context) error { return nil }

func (m *MemoryRepository) CountUsers(_ context.Context) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.users), nil
}

func (m *MemoryRepository) CreateUser(_ context.Context, user auth.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.usersByName[user.Username]; exists {
		return ErrDuplicate
	}
	m.users[user.ID] = user
	m.usersByName[user.Username] = user.ID
	return nil
}

func (m *MemoryRepository) GetUserByUsername(_ context.Context, username string) (auth.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.usersByName[username]
	if !ok {
		return auth.User{}, ErrNotFound
	}
	return m.users[id], nil
}

func (m *MemoryRepository) GetUserByID(_ context.Context, id uuid.UUID) (auth.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[id]
	if !ok {
		return auth.User{}, ErrNotFound
	}
	return u, nil
}

func (m *MemoryRepository) CreateSession(_ context.Context, s auth.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[s.TokenHash] = s
	return nil
}

func (m *MemoryRepository) GetSession(_ context.Context, tokenHash string) (auth.Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[tokenHash]
	if !ok {
		return auth.Session{}, ErrNotFound
	}
	return s, nil
}

func (m *MemoryRepository) DeleteSession(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, tokenHash)
	return nil
}

func (m *MemoryRepository) CreateCollectorToken(_ context.Context, t auth.CollectorToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.collectorTokens[t.ID] = t
	return nil
}

func (m *MemoryRepository) ListCollectorTokens(_ context.Context) ([]auth.CollectorToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]auth.CollectorToken, 0, len(m.collectorTokens))
	for _, t := range m.collectorTokens {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAtUTC.Before(out[j].CreatedAtUTC) })
	return out, nil
}

func (m *MemoryRepository) GetActiveCollectorTokenByHash(_ context.Context, tokenHash string) (auth.CollectorToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.collectorTokens {
		if t.TokenHash == tokenHash && t.RevokedAtUTC == nil {
			return t, nil
		}
	}
	return auth.CollectorToken{}, ErrNotFound
}

func (m *MemoryRepository) RevokeCollectorToken(_ context.Context, id uuid.UUID, revokedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.collectorTokens[id]
	if !ok {
		return ErrNotFound
	}
	t.RevokedAtUTC = &revokedAt
	m.collectorTokens[id] = t
	return nil
}

func (m *MemoryRepository) TouchCollectorToken(_ context.Context, id uuid.UUID, usedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.collectorTokens[id]; ok {
		t.LastUsedAt = &usedAt
		m.collectorTokens[id] = t
	}
	return nil
}

func (m *MemoryRepository) CreateKioskToken(_ context.Context, t auth.KioskToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.kioskTokens[t.ID] = t
	return nil
}

func (m *MemoryRepository) ListKioskTokens(_ context.Context) ([]auth.KioskToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]auth.KioskToken, 0, len(m.kioskTokens))
	for _, t := range m.kioskTokens {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAtUTC.Before(out[j].CreatedAtUTC) })
	return out, nil
}

func (m *MemoryRepository) GetActiveKioskTokenByHash(_ context.Context, tokenHash string) (auth.KioskToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.kioskTokens {
		if t.TokenHash == tokenHash && t.RevokedAtUTC == nil {
			return t, nil
		}
	}
	return auth.KioskToken{}, ErrNotFound
}

func (m *MemoryRepository) RevokeKioskToken(_ context.Context, id uuid.UUID, revokedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.kioskTokens[id]
	if !ok {
		return ErrNotFound
	}
	t.RevokedAtUTC = &revokedAt
	m.kioskTokens[id] = t
	return nil
}

func (m *MemoryRepository) TouchKioskToken(_ context.Context, id uuid.UUID, usedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.kioskTokens[id]; ok {
		t.LastUsedAt = &usedAt
		m.kioskTokens[id] = t
	}
	return nil
}

func (m *MemoryRepository) CreateSpace(_ context.Context, space domain.Space) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.spaces[space.ID] = space
	return nil
}

func (m *MemoryRepository) ListSpaces(_ context.Context) ([]domain.Space, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Space, 0, len(m.spaces))
	for _, s := range m.spaces {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *MemoryRepository) GetSpace(_ context.Context, id uuid.UUID) (domain.Space, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.spaces[id]
	if !ok {
		return domain.Space{}, ErrNotFound
	}
	return s, nil
}

func (m *MemoryRepository) UpdateSpace(_ context.Context, space domain.Space) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.spaces[space.ID]; !ok {
		return ErrNotFound
	}
	m.spaces[space.ID] = space
	return nil
}

func (m *MemoryRepository) DeleteSpace(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.spaces[id]; !ok {
		return ErrNotFound
	}
	delete(m.spaces, id)
	return nil
}

func (m *MemoryRepository) UpsertSensor(_ context.Context, sensor domain.Sensor) (domain.Sensor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := sensor.SourceSystem + "::" + sensor.ExternalDeviceID
	if existingID, ok := m.sensorsByExt[key]; ok {
		cur := m.sensors[existingID]
		if sensor.SpaceID != nil {
			cur.SpaceID = sensor.SpaceID
		}
		if cur.DisplayName == "" && sensor.DisplayName != "" {
			cur.DisplayName = sensor.DisplayName
		}
		// Only advance telemetry metadata if timestamp is newer or unset (prevents out-of-order replay regression).
		isNewer := sensor.LastSeenAtUTC != nil && (cur.LastSeenAtUTC == nil || !sensor.LastSeenAtUTC.Before(*cur.LastSeenAtUTC))
		if isNewer {
			if sensor.BatteryPercent != nil {
				cur.BatteryPercent = sensor.BatteryPercent
			}
			if sensor.Availability != "" {
				cur.Availability = sensor.Availability
			}
			cur.LastSeenAtUTC = sensor.LastSeenAtUTC
		}
		m.sensors[existingID] = cur
		return cur, nil
	}
	if sensor.ID == uuid.Nil {
		sensor.ID = uuid.New()
	}
	m.sensors[sensor.ID] = sensor
	m.sensorsByExt[key] = sensor.ID
	return sensor, nil
}

func (m *MemoryRepository) ListSensors(_ context.Context) ([]domain.Sensor, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Sensor, 0, len(m.sensors))
	for _, s := range m.sensors {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	return out, nil
}

func (m *MemoryRepository) ListSensorsBySpace(_ context.Context, spaceID uuid.UUID) ([]domain.Sensor, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Sensor, 0)
	for _, s := range m.sensors {
		if s.SpaceID != nil && *s.SpaceID == spaceID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *MemoryRepository) UpdateSensorAssignment(_ context.Context, sensorID uuid.UUID, spaceID *uuid.UUID, displayName string) (domain.Sensor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sensors[sensorID]
	if !ok {
		return domain.Sensor{}, ErrNotFound
	}
	s.SpaceID = spaceID
	if displayName != "" {
		s.DisplayName = displayName
	}
	m.sensors[sensorID] = s
	return s, nil
}

func (m *MemoryRepository) UpdateSensorForwarding(_ context.Context, sensorID uuid.UUID, enabled bool, externalDeviceID *string) (domain.Sensor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sensors[sensorID]
	if !ok {
		return domain.Sensor{}, ErrNotFound
	}
	s.SentinelForwardEnabled = enabled
	s.SentinelExternalDeviceID = externalDeviceID
	m.sensors[sensorID] = s
	return s, nil
}

func (m *MemoryRepository) CreateCalibration(_ context.Context, c domain.SensorCalibration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sensors[c.SensorID]; !ok {
		return ErrNotFound
	}
	m.calibrations = append(m.calibrations, c)
	return nil
}

func (m *MemoryRepository) ListCalibrations(_ context.Context, sensorID uuid.UUID) ([]domain.SensorCalibration, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.SensorCalibration, 0)
	for _, c := range m.calibrations {
		if c.SensorID == sensorID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ValidFromUTC.After(out[j].ValidFromUTC) })
	return out, nil
}

func (m *MemoryRepository) ListDashboards(_ context.Context) ([]domain.Dashboard, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Dashboard, 0, len(m.dashboards))
	for _, d := range m.dashboards {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *MemoryRepository) UpsertDashboard(_ context.Context, d domain.Dashboard) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d.IsDefault {
		for id, existing := range m.dashboards {
			if id != d.ID && existing.IsDefault {
				existing.IsDefault = false
				m.dashboards[id] = existing
			}
		}
	}
	if prev, ok := m.dashboards[d.ID]; ok {
		d.CreatedAtUTC = prev.CreatedAtUTC
	}
	m.dashboards[d.ID] = d
	return nil
}

func (m *MemoryRepository) DeleteDashboard(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.dashboards[id]; !ok {
		return ErrNotFound
	}
	delete(m.dashboards, id)
	return nil
}

func (m *MemoryRepository) AddCalibration(c domain.SensorCalibration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calibrations = append(m.calibrations, c)
}

func (m *MemoryRepository) GetActiveCalibration(_ context.Context, sensorID uuid.UUID, metric domain.MetricType, atUTC time.Time) (*domain.SensorCalibration, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var best *domain.SensorCalibration
	for i := range m.calibrations {
		c := m.calibrations[i]
		if c.SensorID == sensorID && c.MetricType == metric && !c.ValidFromUTC.After(atUTC) {
			if best == nil || c.ValidFromUTC.After(best.ValidFromUTC) {
				copyC := c
				best = &copyC
			}
		}
	}
	return best, nil
}

func (m *MemoryRepository) InsertObservationIdempotent(_ context.Context, obs domain.Observation) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var extKey string
	if obs.CollectorID != nil && obs.ExternalReadingID != nil {
		extKey = fmt.Sprintf("%s::%s::%d", obs.CollectorID.String(), *obs.ExternalReadingID, obs.ObservedAtUTC.UTC().UnixNano())
		if _, exists := m.dedupExternal[extKey]; exists {
			return false, nil
		}
	}

	stKey := fmt.Sprintf("%s::%s::%d", obs.SensorID.String(), obs.MetricType, obs.ObservedAtUTC.UTC().UnixNano())
	if _, exists := m.dedupSensorTime[stKey]; exists {
		return false, nil
	}

	if extKey != "" {
		m.dedupExternal[extKey] = struct{}{}
	}
	m.dedupSensorTime[stKey] = struct{}{}

	m.observations = append(m.observations, obs)
	return true, nil
}

func (m *MemoryRepository) GetAllLatestObservations(_ context.Context) (map[uuid.UUID][]domain.Observation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	bySpaceMetric := make(map[uuid.UUID]map[domain.MetricType]domain.Observation)
	for _, obs := range m.observations {
		if obs.SpaceID == nil {
			continue
		}
		spMap, ok := bySpaceMetric[*obs.SpaceID]
		if !ok {
			spMap = make(map[domain.MetricType]domain.Observation)
			bySpaceMetric[*obs.SpaceID] = spMap
		}
		cur, exists := spMap[obs.MetricType]
		if !exists || obs.ObservedAtUTC.After(cur.ObservedAtUTC) {
			spMap[obs.MetricType] = obs
		}
	}
	result := make(map[uuid.UUID][]domain.Observation, len(bySpaceMetric))
	for spID, spMap := range bySpaceMetric {
		list := make([]domain.Observation, 0, len(spMap))
		for _, obs := range spMap {
			list = append(list, obs)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].MetricType < list[j].MetricType })
		result[spID] = list
	}
	return result, nil
}

func (m *MemoryRepository) GetLatestObservationsBySpace(_ context.Context, spaceID uuid.UUID) ([]domain.Observation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	latestByMetric := make(map[domain.MetricType]domain.Observation)
	for _, obs := range m.observations {
		if obs.SpaceID == nil || *obs.SpaceID != spaceID {
			continue
		}
		cur, exists := latestByMetric[obs.MetricType]
		if !exists || obs.ObservedAtUTC.After(cur.ObservedAtUTC) {
			latestByMetric[obs.MetricType] = obs
		}
	}
	out := make([]domain.Observation, 0, len(latestByMetric))
	for _, obs := range latestByMetric {
		out = append(out, obs)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MetricType < out[j].MetricType })
	return out, nil
}

func (m *MemoryRepository) GetHistory(_ context.Context, spaceID uuid.UUID, metric domain.MetricType, fromUTC, toUTC time.Time) ([]domain.Observation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.Observation
	for _, obs := range m.observations {
		if obs.SpaceID == nil || *obs.SpaceID != spaceID || obs.MetricType != metric {
			continue
		}
		if obs.ObservedAtUTC.Before(fromUTC) || obs.ObservedAtUTC.After(toUTC) {
			continue
		}
		out = append(out, obs)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ObservedAtUTC.Before(out[j].ObservedAtUTC) })
	return out, nil
}
