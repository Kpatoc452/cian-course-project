package httpapi

import (
	"net/http"

	"cian/internal/core"
)

func (rt *router) registerReports(s core.ReportingAPI) {
	rt.route("GET", "/contracts/{id}/report", byID(s.Report))
	rt.route("GET", "/reports", func(q request) (any, int, error) {
		out, e := s.Reports(q.Context, q.actor, q.query.Get("from"), q.query.Get("to"), q.page)
		return out, http.StatusOK, e
	})
}
