package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cian/internal/auth"
	"cian/internal/core"
	"cian/internal/httpapi"
	"cian/internal/postgres"
	"cian/internal/provision"
	"cian/migrations"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	startupTimeout    = 30 * time.Second
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 16 << 10
	shutdownTimeout   = 15 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func env(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

func run(ctx context.Context) error {
	startup, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	// When the URL omits credentials, pgx reads the password from PGPASSWORD.
	migrate := len(os.Args) == 2 && os.Args[1] == "migrate"
	if len(os.Args) > 1 && !migrate {
		return errors.New("usage: api [migrate]")
	}
	role := provision.AppRole
	if migrate {
		role = "cian"
	}
	cfg, err := pgxpool.ParseConfig(env("DATABASE_URL", "postgres://"+role+"@127.0.0.1:55432/cian?sslmode=disable"))
	if err != nil {
		return err
	}
	cfg.ConnConfig.RuntimeParams["DateStyle"] = "ISO, YMD"
	db, err := pgxpool.NewWithConfig(startup, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if migrate {
		if err = migrations.Apply(ctx, db); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		return provision.Grant(ctx, db, provision.AppRole, os.Getenv("APP_DB_PASSWORD"))
	}
	if err = provision.Verify(startup, db); err != nil {
		return fmt.Errorf("check API role: %w", err)
	}
	store := postgres.New(db)
	users := auth.New(store)
	if err = users.Bootstrap(startup, env("ADMIN_EMAIL", "admin@example.com"), os.Getenv("ADMIN_PASSWORD")); err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	cancel()
	srv := &http.Server{
		Addr:              env("HTTP_ADDR", "127.0.0.1:8080"),
		Handler:           httpapi.New(core.New(store), users),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
	}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("starting rental API", "address", srv.Addr)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), shutdownTimeout)
		defer stop()
		if err := srv.Shutdown(shutdown); err != nil {
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
