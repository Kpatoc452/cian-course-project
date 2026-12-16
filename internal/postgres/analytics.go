package postgres

import (
	"context"
	"fmt"

	"cian/internal/core"
	"cian/internal/entity"

	"github.com/jackc/pgx/v5"
)

type analyticsStatement struct {
	sql  string
	scan pgx.RowToFunc[entity.AnalyticsRow]
}

func (s *Store) Analytics(ctx context.Context, landlordID int64, query core.AnalyticsQuery) ([]entity.AnalyticsRow, error) {
	stmt, err := analyticsQuery(query.Name)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, stmt.sql, landlordID, query.From, query.To, query.Limit, query.Offset)
	if err != nil {
		return nil, fmt.Errorf("query analytics %s: %w", query.Name, err)
	}
	return pgx.CollectRows(rows, stmt.scan)
}

func (s *Store) RefreshAnalytics(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, "REFRESH MATERIALIZED VIEW CONCURRENTLY mv_daily_payments")
	return err
}

// AnalyticsSQL exposes the same statement to EXPLAIN as the API executes.
func AnalyticsSQL(name string) (string, error) {
	stmt, err := analyticsQuery(name)
	return stmt.sql, err
}

func analyticsQuery(name string) (analyticsStatement, error) {
	switch name {
	case core.ReportOccupancy:
		return occupancyQuery(), nil
	case core.ReportFunnel:
		return funnelQuery(), nil
	case core.ReportRevenue:
		return revenueQuery(), nil
	case core.ReportCancellations:
		return cancellationsQuery(), nil
	case core.ReportDemand:
		return demandQuery(), nil
	case core.ReportDurations:
		return durationsQuery(), nil
	case core.ReportArrears:
		return arrearsQuery(), nil
	case core.ReportPerformance:
		return performanceQuery(), nil
	default:
		return analyticsStatement{}, core.ErrNotFound
	}
}

func scanAnalytics[T entity.AnalyticsRow](row pgx.CollectableRow) (entity.AnalyticsRow, error) {
	return pgx.RowToStructByName[T](row)
}
