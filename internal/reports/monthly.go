package reports

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
	"github.com/hestias-harmony/hestias-harmony/internal/storage"
)

// Service generates deterministic, epistemically honest monthly climate reports (FR-046, FR-047, UC-07).
type Service struct {
	repo           storage.Repository
	staleThreshold time.Duration
}

func NewService(repo storage.Repository, staleThreshold time.Duration) *Service {
	if staleThreshold <= 0 {
		staleThreshold = 90 * time.Minute
	}
	return &Service{
		repo:           repo,
		staleThreshold: staleThreshold,
	}
}

// GenerateMonthlyReport builds and persists a structured report for (year, month)
// evaluated in the configured IANA time zone (correctly handling DST 23h/25h days).
// Missing sensor capabilities are explicitly listed rather than fabricated.
func (s *Service) GenerateMonthlyReport(ctx context.Context, year, month int, loc *time.Location, notify bool) (domain.MonthlyReport, error) {
	if loc == nil {
		loc = time.UTC
	}
	monthStartLocal := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc)
	monthEndLocal := monthStartLocal.AddDate(0, 1, 0)
	fromUTC := monthStartLocal.UTC()
	toUTC := monthEndLocal.UTC()

	spaces, err := s.repo.ListSpaces(ctx)
	if err != nil {
		return domain.MonthlyReport{}, err
	}
	sessions, _ := s.repo.ListVentilationSessions(ctx, nil, 200)

	payload := domain.MonthlyReportPayload{
		Spaces:       make([]domain.MonthlySpaceReport, 0, len(spaces)),
		EvidenceType: domain.EvidenceDerived,
		Notes:        make([]string, 0, 3),
	}

	var indoorSum float64
	var indoorCount int
	var indoorMin, indoorMax float64
	anyTempOnly := false

	for _, sp := range spaces {
		obs, err := s.repo.GetHistory(ctx, sp.ID, domain.MetricTemperature, fromUTC, toUTC)
		if err != nil {
			return domain.MonthlyReport{}, err
		}
		points := make([]domain.TimeSeriesPoint, 0, len(obs))
		for _, o := range obs {
			if !o.ObservedAtUTC.Before(toUTC) {
				continue // Strictly half-open [fromUTC, toUTC) so exact midnight points are never double-counted.
			}
			points = append(points, domain.TimeSeriesPoint{
				ObservedAtUTC: o.ObservedAtUTC.UTC(),
				Value:         o.CorrectedValue,
				RawValue:      o.RawValue,
				QualityStatus: o.QualityStatus,
			})
		}
		stats := domain.ComputeTimeWeightedStats(points, fromUTC, toUTC, s.staleThreshold)

		// Explicitly check optional sensor availability so missing metrics are never fabricated.
		missing := make([]domain.MetricType, 0, 2)
		if rhObs, _ := s.repo.GetHistory(ctx, sp.ID, domain.MetricRelativeHumidity, fromUTC, toUTC); len(rhObs) == 0 {
			missing = append(missing, domain.MetricRelativeHumidity)
			anyTempOnly = true
		}
		if co2Obs, _ := s.repo.GetHistory(ctx, sp.ID, domain.MetricCO2, fromUTC, toUTC); len(co2Obs) == 0 {
			missing = append(missing, domain.MetricCO2)
		}

		spSessions := 0
		spAchieved := 0
		for _, sess := range sessions {
			if sess.SpaceID != sp.ID {
				continue
			}
			if !sess.StartedAtUTC.Before(fromUTC) && sess.StartedAtUTC.Before(toUTC) {
				spSessions++
				payload.TotalVentilationSessions++
				if sess.GoalAchieved != nil && *sess.GoalAchieved {
					spAchieved++
				}
			}
		}

		payload.Spaces = append(payload.Spaces, domain.MonthlySpaceReport{
			SpaceID:          sp.ID,
			SpaceName:        sp.Name,
			ZoneType:         sp.ZoneType,
			MinTempC:         stats.Min,
			MaxTempC:         stats.Max,
			TimeWeightedAvgC: stats.TimeWeightedAvg,
			SampleCount:      stats.SampleCount,
			DataIncomplete:   stats.DataIncomplete,
			MissingMetrics:   missing,
			SessionCount:     spSessions,
			AchievedSessions: spAchieved,
		})

		// Strictly indoor-only house summary (FR-003)
		if sp.ZoneType == domain.ZoneIndoor && stats.TimeWeightedAvg != nil {
			if indoorCount == 0 {
				indoorMin = *stats.Min
				indoorMax = *stats.Max
			} else {
				if *stats.Min < indoorMin {
					indoorMin = *stats.Min
				}
				if *stats.Max > indoorMax {
					indoorMax = *stats.Max
				}
			}
			indoorSum += *stats.TimeWeightedAvg
			indoorCount++
		}
	}

	if indoorCount > 0 {
		avg := round2(indoorSum / float64(indoorCount))
		minR := round2(indoorMin)
		maxR := round2(indoorMax)
		payload.IndoorAverageTempC = &avg
		payload.IndoorMinTempC = &minR
		payload.IndoorMaxTempC = &maxR

		// Month-over-month comparison when previous report exists (FR-047)
		prevMonth := monthStartLocal.AddDate(0, -1, 0)
		if prev, err := s.repo.GetMonthlyReport(ctx, prevMonth.Year(), int(prevMonth.Month())); err == nil {
			if prev.Payload.IndoorAverageTempC != nil {
				delta := round2(avg - *prev.Payload.IndoorAverageTempC)
				payload.PrevMonthIndoorAvgDeltaC = &delta
			}
		}
	}

	if anyTempOnly {
		payload.Notes = append(payload.Notes, "Some or all spaces operate in temperature-only mode; missing humidity/CO₂ metrics are explicitly marked unavailable.")
	}
	payload.Notes = append(payload.Notes, fmt.Sprintf("Calendar boundaries evaluated in %s (%s to %s UTC).", loc.String(), fromUTC.Format(time.RFC3339), toUTC.Format(time.RFC3339)))

	now := time.Now().UTC()
	report := domain.MonthlyReport{
		ID:           uuid.New(),
		Year:         year,
		Month:        month,
		Timezone:     loc.String(),
		Payload:      payload,
		CreatedAtUTC: now,
	}
	if err := s.repo.SaveMonthlyReport(ctx, report); err != nil {
		return domain.MonthlyReport{}, err
	}

	if notify {
		_, _ = s.repo.CreateNotificationIfNotRecent(ctx, domain.Notification{
			ID:                uuid.New(),
			DedupKey:          fmt.Sprintf("report_ready:%04d-%02d", year, month),
			Category:          "report_ready",
			Severity:          "info",
			Title:             fmt.Sprintf("Monthly Climate Report Ready (%04d-%02d)", year, month),
			Body:              fmt.Sprintf("Your automated climate report for %04d-%02d is now available in Hestia's Harmony.", year, month),
			Reason:            "Completed calendar month rollover.",
			RecommendedAction: "View monthly report",
			EvidenceType:      domain.EvidenceDerived,
			CreatedAtUTC:      now,
		}, 30*24*time.Hour)
	}

	return report, nil
}

// EnsurePreviousMonthReport checks whether the most recently completed calendar month
// already has a persisted report; if not, it generates it automatically and notifies the user (UC-07).
func (s *Service) EnsurePreviousMonthReport(ctx context.Context, nowUTC time.Time, loc *time.Location) error {
	if loc == nil {
		loc = time.UTC
	}
	nowLocal := nowUTC.In(loc)
	// Anchor to day 1 before subtracting 1 month so month-end dates (e.g. Mar 31) never overflow into the current month.
	prev := time.Date(nowLocal.Year(), nowLocal.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
	if _, err := s.repo.GetMonthlyReport(ctx, prev.Year(), int(prev.Month())); err == nil {
		return nil // Already generated
	}
	_, err := s.GenerateMonthlyReport(ctx, prev.Year(), int(prev.Month()), loc, true)
	return err
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
