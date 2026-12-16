package httpapi

import (
	"net/http"

	"cian/internal/core"
)

func (rt *router) registerApartments(s core.CatalogAPI) {
	rt.route("POST", "/apartments", create(s.CreateApartment))
	rt.route("GET", "/apartments", list(s.Apartments))
	rt.route("GET", "/apartments/{id}", byID(s.Apartment))
	rt.empty("DELETE", "/apartments/{id}", func(q request) (any, int, error) {
		return nil, http.StatusNoContent, s.DeleteApartment(q.Context, q.actor, q.id)
	})
	rt.route("PUT", "/apartments/{id}", update(s.UpdateApartment))
}
