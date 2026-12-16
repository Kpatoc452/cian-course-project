package core

import (
	"context"

	"cian/internal/entity"
)

type ReportingAPI interface {
	Report(context.Context, entity.Actor, int64) (entity.Report, error)
	Reports(context.Context, entity.Actor, string, string, Page) ([]entity.Report, error)
	Analytics(context.Context, entity.Actor, AnalyticsQuery) ([]entity.AnalyticsRow, error)
	RefreshAnalytics(context.Context, entity.Actor) error
}

type ReportingRepository interface {
	Reports(context.Context, entity.Actor, string, string, string, Page) ([]entity.Report, error)
	Analytics(ctx context.Context, landlordID int64, query AnalyticsQuery) ([]entity.AnalyticsRow, error)
	RefreshAnalytics(context.Context) error
}
