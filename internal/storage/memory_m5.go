package storage

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

func (m *MemoryRepository) SaveMonthlyReport(_ context.Context, r domain.MonthlyReport) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%04d-%02d", r.Year, r.Month)
	m.monthlyReports[key] = r
	return nil
}

func (m *MemoryRepository) GetMonthlyReport(_ context.Context, year, month int) (domain.MonthlyReport, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	key := fmt.Sprintf("%04d-%02d", year, month)
	r, ok := m.monthlyReports[key]
	if !ok {
		return domain.MonthlyReport{}, ErrNotFound
	}
	return r, nil
}

func (m *MemoryRepository) ListMonthlyReports(_ context.Context, limit int) ([]domain.MonthlyReport, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.MonthlyReport, 0, len(m.monthlyReports))
	for _, r := range m.monthlyReports {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Year != out[j].Year {
			return out[i].Year > out[j].Year
		}
		return out[i].Month > out[j].Month
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryRepository) GetRetentionSettings(_ context.Context) (domain.RetentionSettings, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.retention, nil
}

func (m *MemoryRepository) UpdateRetentionSettings(_ context.Context, s domain.RetentionSettings) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retention = s
	return nil
}

func (m *MemoryRepository) RunHourlyRollupAndRetention(_ context.Context, _ time.Time) error {
	return nil
}
