package auth

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"cian/internal/core"
	"cian/internal/entity"

	"golang.org/x/crypto/bcrypt"
)

type Registration struct {
	Credentials
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

type BlockInput struct {
	Blocked *bool `json:"blocked"`
}

func (s *Service) Bootstrap(ctx context.Context, email, password string) error {
	exists, err := s.store.HasAdmin(ctx)
	if err != nil || exists {
		return err
	}
	if password == "" {
		return fmt.Errorf("set ADMIN_PASSWORD (%d–%d bytes) for first startup", minPasswordBytes, maxPasswordBytes)
	}
	_, err = s.createUser(ctx, nil, Registration{Credentials{email, password}, "Administrator", entity.RoleAdmin})
	return err
}

func (s *Service) Register(ctx context.Context, in Registration) (entity.User, error) {
	if in.Role != entity.RoleTenant && in.Role != entity.RoleLandlord {
		return entity.User{}, core.ErrInvalid
	}
	return s.createUser(ctx, nil, in)
}

func (s *Service) Create(ctx context.Context, a entity.Actor, in Registration) (entity.User, error) {
	if a.Role != entity.RoleAdmin {
		return entity.User{}, core.ErrForbidden
	}
	return s.createUser(ctx, &a.ID, in)
}

func (s *Service) createUser(ctx context.Context, actor *int64, in Registration) (u entity.User, err error) {
	email := normalize(in.Email)
	name := strings.TrimSpace(in.FullName)
	addr, e := mail.ParseAddress(email)
	if e != nil || addr.Address != email || len(email) > maxEmailBytes ||
		name == "" || utf8.RuneCountInString(name) > maxFullNameLength || strings.ContainsRune(name, 0) ||
		len(in.Password) < minPasswordBytes || len(in.Password) > maxPasswordBytes {
		return u, core.ErrInvalid
	}
	switch in.Role {
	case entity.RoleTenant, entity.RoleLandlord, entity.RoleAdmin:
	default:
		return u, core.ErrInvalid
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if e != nil {
		return u, e
	}

	u.Email, u.Role, u.FullName = email, in.Role, name
	return s.store.AddUser(ctx, actor, u, string(hash))
}

func (s *Service) Users(ctx context.Context, a entity.Actor, p core.Page) ([]entity.User, error) {
	if a.Role != entity.RoleAdmin {
		return nil, core.ErrForbidden
	}

	return s.store.ListUsers(ctx, p)
}

func (s *Service) Block(ctx context.Context, a entity.Actor, id int64, in BlockInput) (u entity.User, err error) {
	if a.Role != entity.RoleAdmin {
		return u, core.ErrForbidden
	}
	if in.Blocked == nil {
		return u, core.ErrInvalid
	}
	if id == a.ID && *in.Blocked {
		return u, core.ErrConflict
	}

	return s.store.SetBlocked(ctx, a.ID, id, *in.Blocked)
}
