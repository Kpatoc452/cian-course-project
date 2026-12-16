// Package auth manages account policy, passwords and session credentials.
package auth

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"cian/internal/core"
	"cian/internal/entity"
)

const (
	maxEmailBytes     = 254
	maxFullNameLength = 200
	minPasswordBytes  = 8
	maxPasswordBytes  = 72 // bcrypt input limit
	sessionTokenBytes = 32
)

type Store interface {
	HasAdmin(context.Context) (bool, error)
	AddUser(context.Context, *int64, entity.User, string) (entity.User, error)
	ListUsers(context.Context, core.Page) ([]entity.User, error)
	SetBlocked(context.Context, int64, int64, bool) (entity.User, error)
	FindUser(context.Context, string) (entity.User, string, error)
	IssueSession(context.Context, int64, []byte) (time.Time, error)
	SessionActor(context.Context, []byte) (entity.Actor, error)
	Revoke(context.Context, []byte) error
	Events(context.Context, core.Page) ([]json.RawMessage, error)
	Denied(context.Context, *int64, string, int) error
	Ping(context.Context) error
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store} }

func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (s *Service) Ping(ctx context.Context) error { return s.store.Ping(ctx) }
