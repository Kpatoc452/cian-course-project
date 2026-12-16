package httpapi

import (
	"cian/internal/core"
)

func (rt *router) registerApplications(s core.RentalAPI) {
	rt.route("POST", "/applications", create(s.Apply))
	rt.route("GET", "/applications", list(s.Applications))
	rt.command("/applications/{id}/withdraw", byID(s.Withdraw))
	rt.command("/applications/{id}/reject", byID(s.Reject))
	rt.command("/applications/{id}/accept", func(q request) (any, int, error) {
		out, created, e := s.Accept(q.Context, q.actor, q.id)
		return out, creationStatus(created), e
	})
}
