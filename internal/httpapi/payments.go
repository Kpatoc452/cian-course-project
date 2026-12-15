package httpapi

import (
	"net/http"

	"cian/internal/core"
	"cian/internal/entity"
)

func (rt *router) registerPayments(s core.FinanceAPI) {
	rt.route("GET", "/contracts/{id}/accruals", byID(s.Accruals))
	rt.route("GET", "/contracts/{id}/payments", func(q request) (any, int, error) {
		out, e := s.Payments(q.Context, q.actor, q.id, q.page)
		return out, http.StatusOK, e
	})
	rt.route("POST", "/contracts/{id}/payments", func(q request) (any, int, error) {
		in, e := body[entity.PaymentDetails](q)
		if e != nil {
			return nil, 0, e
		}
		out, created, e := s.Pay(q.Context, q.actor, q.id, in, q.Header.Get("Idempotency-Key"))
		return out, creationStatus(created), e
	})
}
