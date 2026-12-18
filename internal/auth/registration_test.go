package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"cian/internal/auth"
	"cian/internal/core"
	"cian/internal/entity"
	"golang.org/x/crypto/bcrypt"
)

type registrationStore struct {
	auth.Store
	actor *int64
	hash  string
}

func (s *registrationStore) AddUser(_ context.Context, actor *int64, u entity.User, hash string) (entity.User, error) {
	s.actor, s.hash = actor, hash
	u.ID = 1
	return u, nil
}

func TestRegisterValidatesBeforeWriting(t *testing.T) {
	valid := auth.Registration{
		Credentials: auth.Credentials{Email: "  User@Example.test  ", Password: "длинный пароль"},
		FullName:    "  Имя  ", Role: entity.RoleTenant,
	}
	for name, mutate := range map[string]func(*auth.Registration){
		"admin":               func(r *auth.Registration) { r.Role = entity.RoleAdmin },
		"missing role":        func(r *auth.Registration) { r.Role = "" },
		"unknown role":        func(r *auth.Registration) { r.Role = "GUEST" },
		"invalid address":     func(r *auth.Registration) { r.Email = "invalid" },
		"empty name":          func(r *auth.Registration) { r.FullName = "  " },
		"short password":      func(r *auth.Registration) { r.Password = "1234567" },
		"long UTF-8 password": func(r *auth.Registration) { r.Password = strings.Repeat("я", 37) },
	} {
		t.Run(name, func(t *testing.T) {
			input := valid
			mutate(&input)
			store := &registrationStore{}
			_, err := auth.New(store).Register(t.Context(), input)
			if !errors.Is(err, core.ErrInvalid) || store.hash != "" {
				t.Fatalf("want invalid input and no write, got %v", err)
			}
		})
	}
	store := &registrationStore{}
	user, err := auth.New(store).Register(t.Context(), valid)
	if err != nil {
		t.Fatal(err)
	}
	if store.actor != nil || user.Email != "user@example.test" || user.FullName != "Имя" || user.Role != valid.Role {
		t.Fatal("incorrect public registration data")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(store.hash), []byte(valid.Password)); err != nil {
		t.Fatal("stored password is not a valid bcrypt hash")
	}
}
