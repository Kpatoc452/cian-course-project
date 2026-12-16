package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"cian/internal/core"
	"cian/internal/entity"

	"golang.org/x/crypto/bcrypt"
)

type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Session struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expires_at"`
	User      entity.User `json:"user"`
}

func digest(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }
func (s *Service) Login(ctx context.Context, in Credentials) (out Session, err error) {
	if len(in.Email) > maxEmailBytes || strings.ContainsRune(in.Email, 0) {
		return out, core.ErrUnauthorized
	}

	u, hash, err := s.store.FindUser(ctx, normalize(in.Email))
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return out, err
	}
	// A missing user incurs the same password hashing cost.
	if err != nil {
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil || err != nil || u.Blocked || len(in.Password) > maxPasswordBytes {
		return Session{}, core.ErrUnauthorized
	}
	var key [sessionTokenBytes]byte
	rand.Read(key[:])
	out.Token = base64.RawURLEncoding.EncodeToString(key[:])

	out.User = u
	out.ExpiresAt, err = s.store.IssueSession(ctx, u.ID, digest(out.Token))
	if err != nil {
		return Session{}, err
	}
	return out, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (a entity.Actor, err error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(sessionTokenBytes) {
		return a, core.ErrUnauthorized
	}

	return s.store.SessionActor(ctx, digest(token))
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.Revoke(ctx, digest(token))
}
