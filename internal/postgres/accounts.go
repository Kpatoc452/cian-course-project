package postgres

import (
	"context"
	"errors"

	"cian/internal/auth"
	"cian/internal/core"
	"cian/internal/entity"

	"github.com/jackc/pgx/v5"
)

const adminLockID int64 = 593804215

var _ auth.Store = (*Store)(nil)

func (s *Store) HasAdmin(ctx context.Context) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE role='ADMIN')").Scan(&exists)
	return exists, err
}

func (s *Store) AddUser(ctx context.Context, actor *int64, u entity.User, hash string) (entity.User, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Only bootstrap needs to serialize concurrent attempts to create the first admin.
		bootstrap := actor == nil && u.Role == entity.RoleAdmin
		if bootstrap {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", adminLockID); err != nil {
				return err
			}
			var exists bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE role='ADMIN')").Scan(&exists); err != nil || exists {
				return err
			}
		}
		err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash,full_name,role) VALUES($1,$2,$3,$4) RETURNING id,role,full_name,email,blocked", u.Email, hash, u.FullName, u.Role).Scan(&u.ID, &u.Role, &u.FullName, &u.Email, &u.Blocked)

		if err != nil {
			return err
		}
		action := "USER_CREATED"
		if actor == nil && !bootstrap {
			action = "USER_REGISTERED"
		}
		_, err = tx.Exec(ctx, "INSERT INTO audit_events(actor_id,action,entity_type,entity_id) VALUES($1,$2,'user',$3)", actor, action, u.ID)
		return err
	})
	if err != nil {
		return entity.User{}, translate(err)
	}
	return u, nil
}

func (s *Store) ListUsers(ctx context.Context, p core.Page) ([]entity.User, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, role, full_name, email, blocked FROM users ORDER BY id LIMIT $1 OFFSET $2", p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (entity.User, error) {
		var u entity.User
		err := row.Scan(&u.ID, &u.Role, &u.FullName, &u.Email, &u.Blocked)
		return u, err
	})
}

func (s *Store) SetBlocked(ctx context.Context, actor, id int64, blocked bool) (u entity.User, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize administrator changes so a concurrent mutual block cannot lock everyone out.
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", adminLockID); e != nil {
			return e
		}
		var active bool
		if e := tx.QueryRow(ctx, "SELECT NOT blocked FROM users WHERE id=$1", actor).Scan(&active); e != nil {
			return e
		}
		if !active {
			return core.ErrUnauthorized
		}
		e := tx.QueryRow(ctx, "UPDATE users SET blocked=$1 WHERE id=$2 RETURNING id,role,full_name,email,blocked", blocked, id).Scan(&u.ID, &u.Role, &u.FullName, &u.Email, &u.Blocked)
		if errors.Is(e, pgx.ErrNoRows) {
			return core.ErrNotFound
		}
		if e != nil {
			return e
		}
		if u.Blocked {
			if _, e = tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", id); e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, "INSERT INTO audit_events(actor_id,action,entity_type,entity_id,details) VALUES($1,'USER_BLOCK_CHANGED','user',$2,jsonb_build_object('blocked',$3::boolean))", actor, id, u.Blocked)
		return e
	})
	return
}

func (s *Store) FindUser(ctx context.Context, email string) (u entity.User, hash string, err error) {
	err = s.pool.QueryRow(ctx, "SELECT id,role,full_name,email,blocked,password_hash FROM users WHERE email=$1", email).Scan(&u.ID, &u.Role, &u.FullName, &u.Email, &u.Blocked, &hash)

	return u, hash, translate(err)
}
