package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const (
	maxBodyBytes   = 64 << 10
	requestTimeout = 20 * time.Second
)

func (rt *router) route(method, path string, f endpoint) {
	rt.handle(method, path, rt.authenticate, f)
}

func (rt *router) authenticate(q *request) error {
	actor, err := rt.users.Authenticate(q.Context, bearer(q.Request))
	q.actor = actor
	return err
}

func (rt *router) handle(method, path string, authenticate func(*request) error, f endpoint) {
	rt.mux.HandleFunc(method+" /api/v1"+path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		q := request{Context: ctx, Request: r}
		var err error
		if authenticate != nil {
			err = authenticate(&q)
		}
		if err == nil {
			err = q.parse()
		}
		var data any
		var code int
		if err == nil {
			data, code, err = f(q)
		}
		if err != nil {
			code, msg := failure(err)
			if code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusNotFound {
				var actor *int64
				if q.actor.ID != 0 {
					actor = &q.actor.ID
				}
				if e := rt.users.Denied(q.Context, actor, r.Pattern, code); e != nil {
					slog.Error("audit access failure", "error", e)
				}
			}
			respond(w, code, map[string]string{"error": msg})
			return
		}
		respond(w, code, data)
	})
}

func bearer(r *http.Request) string {
	kind, key, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(kind, "Bearer") {
		return ""
	}
	return key
}
