package httpapi

import (
	"net/http"

	"cian/internal/core"
	"cian/internal/entity"
)

func (rt *router) registerAnalytics(s core.ReportingAPI) {
	rt.route("GET", "/analytics/{name}", func(q request) (any, int, error) {
		for key := range q.query {
			switch key {
			case "from", "to", "limit", "offset":
			default:
				return nil, 0, core.ErrInvalid
			}
		}
		out, err := s.Analytics(q.Context, q.actor, core.AnalyticsQuery{
			Name: q.PathValue("name"), From: q.query.Get("from"), To: q.query.Get("to"), Page: q.page,
		})
		if out == nil {
			out = []entity.AnalyticsRow{}
		}
		return out, http.StatusOK, err
	})
	rt.command("/analytics/refresh", func(q request) (any, int, error) {
		if len(q.query) != 0 {
			return nil, 0, core.ErrInvalid
		}
		return nil, http.StatusNoContent, s.RefreshAnalytics(q.Context, q.actor)
	})
}
