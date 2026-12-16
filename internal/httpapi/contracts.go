package httpapi

import (
	"cian/internal/core"
)

func (rt *router) registerContracts(s core.RentalAPI) {
	rt.route("GET", "/contracts", list(s.Contracts))
	rt.route("GET", "/contracts/{id}", byID(s.Contract))
	rt.command("/contracts/{id}/cancel", byID(s.Cancel))
	rt.command("/contracts/{id}/complete", byID(s.Complete))
}
