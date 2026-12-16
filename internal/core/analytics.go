package core

import (
	"context"

	"cian/internal/entity"
)

const (
	ReportOccupancy     = "occupancy"
	ReportFunnel        = "funnel"
	ReportRevenue       = "revenue"
	ReportCancellations = "cancellations"
	ReportDemand        = "demand"
	ReportDurations     = "durations"
	ReportArrears       = "arrears"
	ReportPerformance   = "performance"
)

// AnalyticsQuery intentionally has no owner field. Data is always scoped to
// the landlord whose session was authenticated for this request.
type AnalyticsQuery struct {
	Name string
	From string
	To   string
	Page
}

func (s *Service) Analytics(ctx context.Context, actor entity.Actor, query AnalyticsQuery) ([]entity.AnalyticsRow, error) {
	if actor.ID <= 0 || actor.Role != entity.RoleLandlord {
		return nil, ErrForbidden
	}
	switch query.Name {
	case ReportOccupancy, ReportFunnel, ReportRevenue, ReportCancellations,
		ReportDemand, ReportDurations, ReportArrears, ReportPerformance:
	default:
		return nil, ErrNotFound
	}
	if !query.Page.valid() {
		return nil, ErrInvalid
	}
	if _, _, err := period(query.From, query.To); err != nil {
		return nil, err
	}
	return s.store.Analytics(ctx, actor.ID, query)
}

func (s *Service) RefreshAnalytics(ctx context.Context, actor entity.Actor) error {
	if actor.ID <= 0 || actor.Role != entity.RoleAdmin {
		return ErrForbidden
	}
	return s.store.RefreshAnalytics(ctx)
}
