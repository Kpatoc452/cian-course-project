package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"cian/internal/auth"
	"cian/internal/core"
	"cian/internal/entity"
)

type identity interface {
	Authenticate(context.Context, string) (entity.Actor, error)
	Register(context.Context, auth.Registration) (entity.User, error)
	Login(context.Context, auth.Credentials) (auth.Session, error)
	Logout(context.Context, string) error
	Create(context.Context, entity.Actor, auth.Registration) (entity.User, error)
	Users(context.Context, entity.Actor, core.Page) ([]entity.User, error)
	Block(context.Context, entity.Actor, int64, auth.BlockInput) (entity.User, error)
	Audit(context.Context, entity.Actor, core.Page) ([]json.RawMessage, error)
	Denied(context.Context, *int64, string, int) error
	Ping(context.Context) error
}

func (rt *router) registerAuth() {
	rt.handle("POST", "/register", nil, func(q request) (any, int, error) {
		in, err := body[auth.Registration](q)
		if err != nil {
			return nil, 0, err
		}
		user, err := rt.users.Register(q.Context, in)
		return user, http.StatusCreated, err
	})
	rt.handle("POST", "/login", nil, func(q request) (any, int, error) {
		in, e := body[auth.Credentials](q)
		if e != nil {
			return nil, 0, e
		}
		out, e := rt.users.Login(q.Context, in)
		return out, http.StatusOK, e
	})
	rt.command("/logout", func(q request) (any, int, error) {
		return nil, http.StatusNoContent, rt.users.Logout(q.Context, bearer(q.Request))
	})
}
