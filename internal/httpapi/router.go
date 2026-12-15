// Package httpapi translates HTTP requests to application use cases.
package httpapi

import (
	"io"
	"net/http"

	"cian/internal/core"
)

type endpoint func(request) (any, int, error)

type router struct {
	mux   *http.ServeMux
	users identity
}

func New(s core.API, users identity) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if users.Ping(r.Context()) != nil {
			respond(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		respond(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	routes := router{mux: mux, users: users}
	routes.registerAuth()
	routes.registerAdmin()
	routes.registerReviews(s)
	routes.registerApartments(s)
	routes.registerListings(s)
	routes.registerApplications(s)
	routes.registerContracts(s)
	routes.registerPayments(s)
	routes.registerReports(s)
	routes.registerAnalytics(s)
	return mux
}

// Commands without parameters require an empty body, including when
// Content-Length is unknown (chunked requests).
func (rt *router) empty(method, path string, f endpoint) {
	rt.route(method, path, func(q request) (any, int, error) {
		var first [1]byte
		if _, err := io.ReadFull(q.Body, first[:]); err != io.EOF {
			return nil, 0, errUnexpectedBody
		}
		return f(q)
	})
}

func (rt *router) command(path string, f endpoint) { rt.empty("POST", path, f) }
