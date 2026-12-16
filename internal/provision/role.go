// Package provision sets up a database login independently of the HTTP process.
package provision

import (
	"context"
	_ "embed"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed role.sql
var roleSQL string

const AppRole = "cian_app"

// Grant runs only on the migration connection. Pass secrets as bind parameters,
// never interpolate them into the SQL submitted by the client.
func Grant(ctx context.Context, db *pgxpool.Pool, role, password string) error {
	if password == "" || password == db.Config().ConnConfig.Password {
		return errors.New("provide a distinct APP_DB_PASSWORD")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('cian.app_role',$1,true),set_config('cian.app_password',$2,true)", role, password); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, strings.ReplaceAll(roleSQL, "@app", pgx.Identifier{role}.Sanitize()))
		return err
	})
}

// Verify refuses to serve requests using the owner or a privileged login.
func Verify(ctx context.Context, db *pgxpool.Pool) error {
	var ok bool
	err := db.QueryRow(ctx, `SELECT NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
	  AND NOT has_schema_privilege('public','CREATE')
	  AND NOT has_database_privilege(current_database(),'CREATE')
	  AND NOT has_table_privilege('schema_migrations','SELECT')
	  AND NOT has_table_privilege('payments','DELETE')
	  AND NOT has_table_privilege('audit_events','UPDATE')
	  AND has_table_privilege('mv_daily_payments','MAINTAIN')
	  AND has_table_privilege('users','SELECT')
	  FROM pg_roles WHERE rolname=current_user`).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("unsafe or incomplete API database privileges")
	}
	return nil
}
