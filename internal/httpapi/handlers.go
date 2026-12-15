package httpapi

import (
	"context"
	"net/http"

	"cian/internal/core"
	"cian/internal/entity"
)

func creationStatus(created bool) int {
	if created {
		return http.StatusCreated
	}
	return http.StatusOK
}

func create[I, O any](fn func(context.Context, entity.Actor, I) (O, error)) endpoint {
	return func(q request) (any, int, error) {
		in, e := body[I](q)
		if e != nil {
			return nil, 0, e
		}
		out, e := fn(q.Context, q.actor, in)
		return out, http.StatusCreated, e
	}
}
func update[I, O any](fn func(context.Context, entity.Actor, int64, I) (O, error)) endpoint {
	return func(q request) (any, int, error) {
		in, e := body[I](q)
		if e != nil {
			return nil, 0, e
		}
		out, e := fn(q.Context, q.actor, q.id, in)
		return out, http.StatusOK, e
	}
}
func byID[O any](fn func(context.Context, entity.Actor, int64) (O, error)) endpoint {
	return func(q request) (any, int, error) {
		out, e := fn(q.Context, q.actor, q.id)
		return out, http.StatusOK, e
	}
}
func list[O any](fn func(context.Context, entity.Actor, core.Page) ([]O, error)) endpoint {
	return func(q request) (any, int, error) {
		out, e := fn(q.Context, q.actor, q.page)
		if out == nil {
			out = []O{}
		}
		return out, http.StatusOK, e
	}
}
