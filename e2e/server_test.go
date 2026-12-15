package e2e

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"cian/internal/provision"
	"cian/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Supply either a maintenance database URL or an already running local QA server.
// In managed mode only the new database is passed to the child process.
func TestMain(m *testing.M) {
	code, err := runSuite(m)
	if n := responses.Load(); n > 0 {
		fmt.Println("API responses:", n)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "E2E:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func runSuite(m *testing.M) (code int, err error) {
	dsn := os.Getenv("E2E_DATABASE_URL")
	if dsn == "" {
		if baseURL != "" {
			u, e := url.Parse(baseURL)
			if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || password == "" {
				return 1, fmt.Errorf("expected E2E_URL=http://127.0.0.1:PORT and E2E_PASSWORD")
			}
		}
		return m.Run(), nil
	}
	if baseURL != "" {
		return 1, fmt.Errorf("set only one of E2E_URL and E2E_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || u.Query().Has("dbname") || u.Query().Has("database") {
		return 1, fmt.Errorf("expected PostgreSQL URL with database name in path")
	}
	dir, e := os.MkdirTemp("", "cian-e2e-")
	if e != nil {
		return 1, e
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "api")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "../cmd/api")
	build.Stderr = os.Stderr
	if e = build.Run(); e != nil {
		return 1, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	conn, e := pgx.Connect(ctx, dsn)
	if e != nil {
		return 1, e
	}
	defer conn.Close(context.Background())
	db := "cian_e2e_" + unique()
	role := db + "_api"
	provisioned := false
	quoted := pgx.Identifier{db}.Sanitize()
	if _, e = conn.Exec(ctx, "CREATE DATABASE "+quoted); e != nil {
		return 1, e
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if _, dropErr := conn.Exec(cleanup, "DROP DATABASE "+quoted+" WITH (FORCE)"); dropErr != nil {
			err = fmt.Errorf("cleanup %s: %w", db, dropErr)
		} else if provisioned {
			if _, e := conn.Exec(cleanup, "DROP ROLE "+pgx.Identifier{role}.Sanitize()); e != nil {
				err = fmt.Errorf("cleanup %s: %w", role, e)
			}
		}
	}()
	u.Path = "/" + db
	u.RawPath = ""
	fixtureURL = u.String()
	owner, e := pgxpool.New(ctx, fixtureURL)
	if e != nil {
		return 1, e
	}
	defer owner.Close()
	if e = migrations.Apply(ctx, owner); e != nil {
		return 1, e
	}
	appPassword := unique()
	if e = provision.Grant(ctx, owner, role, appPassword); e != nil {
		return 1, e
	}
	provisioned = true
	u.User = url.User(role)
	query := u.Query()
	query.Del("password")
	query.Del("user")
	u.RawQuery = query.Encode()
	runtimeURL, runtimePassword = u.String(), appPassword
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return 1, e
	}
	addr := ln.Addr().String()
	if e = ln.Close(); e != nil {
		return 1, e
	}
	baseURL = "http://" + addr
	password = unique()
	cmd := exec.Command(binary)
	cmd.Env = append(os.Environ(), "DATABASE_URL="+u.String(), "PGPASSWORD="+appPassword, "E2E_DATABASE_URL=", "TEST_DATABASE_URL=", "HTTP_ADDR="+addr, "ADMIN_EMAIL=qa@example.test", "ADMIN_PASSWORD="+password)
	cmd.Stderr = os.Stderr
	if e = cmd.Start(); e != nil {
		return 1, e
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	defer func() {
		client.CloseIdleConnections()
		_ = cmd.Process.Kill()
		<-done
	}()
	for {
		select {
		case e := <-done:
			return 1, fmt.Errorf("server exited during startup: %v", e)
		case <-ctx.Done():
			return 1, fmt.Errorf("waiting for /healthz: %w", ctx.Err())
		case <-time.After(100 * time.Millisecond):
			req, _ := http.NewRequestWithContext(ctx, "GET", baseURL+"/healthz", nil)
			res, requestErr := client.Do(req)
			if requestErr != nil {
				continue
			}
			res.Body.Close()
			if res.StatusCode == 200 {
				fmt.Println("E2E ready", baseURL, db)
				return m.Run(), nil
			}
		}
	}
}
