package httpapi

import (
	"net/http"

	"cian/internal/core"
)

func (rt *router) registerReviews(s core.ReviewAPI) {
	rt.route("POST", "/reviews", create(s.CreateReview))
	rt.route("GET", "/reviews", list(s.Reviews))
	rt.route("GET", "/reviews/{id}", byID(s.Review))
	rt.route("PUT", "/reviews/{id}", update(s.UpdateReview))
	rt.empty("DELETE", "/reviews/{id}", func(q request) (any, int, error) {
		return nil, http.StatusNoContent, s.DeleteReview(q.Context, q.actor, q.id)
	})
}
