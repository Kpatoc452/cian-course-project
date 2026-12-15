package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"cian/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only CREATE/DROP DATABASE run on the maintenance connection. The app and
// every fixture, including failure injection, use a unique disposable database.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.ConnectConfig(ctx, cfg.ConnConfig.Copy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	name := "cian_test_" + rand.Text()
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quoted); err != nil {
			t.Errorf("remove %s: %v", name, err)
		}
	})
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for range 2 {
		if err = migrations.Apply(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

type request struct {
	token, method, path string
	body                any
	key                 string
}

func (r request) run(h http.Handler) *httptest.ResponseRecorder {
	var body bytes.Buffer
	if r.body != nil {
		if err := json.NewEncoder(&body).Encode(r.body); err != nil {
			panic(err)
		}
	}
	req := httptest.NewRequest(r.method, "/api/v1"+r.path, &body)
	req.Header.Set("Content-Type", "application/json")
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	if r.key != "" {
		req.Header.Set("Idempotency-Key", r.key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func (r request) expect(t *testing.T, h http.Handler, status int) []byte {
	t.Helper()
	w := r.run(h)
	if w.Code != status {
		t.Fatalf("%s %s: got %d %s, want %d", r.method, r.path, w.Code, w.Body, status)
	}
	return w.Body.Bytes()
}

func post(token, path string, body any) request {
	return request{token: token, method: "POST", path: path, body: body}
}
func get(token, path string) request { return request{token: token, method: "GET", path: path} }
func decode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Start requests on a shared barrier. Preserve the correspondence between
// response and request so the winning operation can be replayed.
func compete(t *testing.T, h http.Handler, a, b request) (int, []byte) {
	t.Helper()
	type result struct {
		index    int
		response *httptest.ResponseRecorder
	}
	ready := make(chan struct{})
	results := make(chan result, 2)
	for i, r := range []request{a, b} {
		go func() {
			<-ready
			results <- result{i, r.run(h)}
		}()
	}
	close(ready)
	x, y := <-results, <-results
	if y.response.Code == 201 {
		x, y = y, x
	}
	if x.response.Code != 201 || y.response.Code != 409 {
		t.Fatalf("want one creation and one conflict, got %d %s and %d %s", x.response.Code, x.response.Body, y.response.Code, y.response.Body)
	}
	return x.index, x.response.Body.Bytes()
}

func resource(collection string, id int64) string { return fmt.Sprintf("/%s/%d", collection, id) }
