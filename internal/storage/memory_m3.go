package storage

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

func (m *MemoryRepository) ListComfortProfiles(_ context.Context, spaceID *uuid.UUID) ([]domain.ComfortProfile, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.ComfortProfile, 0)
	for _, p := range m.profiles {
		if spaceID != nil && p.SpaceID != *spaceID {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *MemoryRepository) UpsertComfortProfile(_ context.Context, p domain.ComfortProfile) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.spaces[p.SpaceID]; !ok {
		return ErrNotFound
	}
	if prev, ok := m.profiles[p.ID]; ok {
		p.CreatedAtUTC = prev.CreatedAtUTC
	}
	m.profiles[p.ID] = p
	return nil
}

func (m *MemoryRepository) DeleteComfortProfile(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.profiles[id]; !ok {
		return ErrNotFound
	}
	delete(m.profiles, id)
	return nil
}

func (m *MemoryRepository) StartVentilationSession(_ context.Context, s domain.VentilationSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.spaces[s.SpaceID]; !ok {
		return ErrNotFound
	}
	for _, existing := range m.ventilationSessions {
		if existing.SpaceID == s.SpaceID && existing.EndedAtUTC == nil {
			return ErrConflict
		}
	}
	m.ventilationSessions[s.ID] = s
	return nil
}

func (m *MemoryRepository) GetActiveVentilationSession(_ context.Context, spaceID uuid.UUID) (*domain.VentilationSession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.ventilationSessions {
		if s.SpaceID == spaceID && s.EndedAtUTC == nil {
			cp := s
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *MemoryRepository) GetVentilationSession(_ context.Context, id uuid.UUID) (domain.VentilationSession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.ventilationSessions[id]
	if !ok {
		return domain.VentilationSession{}, ErrNotFound
	}
	return s, nil
}

func (m *MemoryRepository) UpdateVentilationSession(_ context.Context, s domain.VentilationSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	prev, ok := m.ventilationSessions[s.ID]
	if !ok {
		return ErrNotFound
	}
	if prev.EndedAtUTC != nil {
		return ErrConflict
	}
	m.ventilationSessions[s.ID] = s
	return nil
}

func (m *MemoryRepository) ListVentilationSessions(_ context.Context, spaceID *uuid.UUID, limit int) ([]domain.VentilationSession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.VentilationSession, 0)
	for _, s := range m.ventilationSessions {
		if spaceID != nil && s.SpaceID != *spaceID {
			continue
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAtUTC.After(out[j].StartedAtUTC) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryRepository) CreateNotificationIfNotRecent(_ context.Context, n domain.Notification, cooldown time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cutoff := n.CreatedAtUTC.Add(-cooldown)
	for _, existing := range m.notifications {
		if existing.DedupKey == n.DedupKey && existing.CreatedAtUTC.After(cutoff) {
			return false, nil
		}
	}
	m.notifications = append(m.notifications, n)
	return true, nil
}

func (m *MemoryRepository) ListNotifications(_ context.Context, limit int) ([]domain.Notification, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Notification, len(m.notifications))
	copy(out, m.notifications)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAtUTC.After(out[j].CreatedAtUTC) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryRepository) MarkNotificationRead(_ context.Context, id uuid.UUID, readAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.notifications {
		if m.notifications[i].ID == id {
			m.notifications[i].ReadAtUTC = &readAt
			return nil
		}
	}
	return ErrNotFound
}

func (m *MemoryRepository) SavePushSubscription(_ context.Context, sub domain.PushSubscription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushSubs[sub.UserID.String()+"::"+sub.Endpoint] = sub
	return nil
}

func (m *MemoryRepository) ListPushSubscriptions(_ context.Context) ([]domain.PushSubscription, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.PushSubscription, 0, len(m.pushSubs))
	for _, sub := range m.pushSubs {
		out = append(out, sub)
	}
	return out, nil
}

func (m *MemoryRepository) DeletePushSubscription(_ context.Context, userID uuid.UUID, endpoint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.pushSubs, userID.String()+"::"+endpoint)
	return nil
}
