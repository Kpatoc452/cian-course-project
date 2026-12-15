// Package e2e exercises the public API over TCP. No application handlers are imported.
package e2e

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"
)

var (
	responses atomic.Int64
	baseURL   = os.Getenv("E2E_URL")
	password  = os.Getenv("E2E_PASSWORD")
	client    = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

func unique() string { return strings.ToLower(rand.Text()) }

func day(offset int) string {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		panic(err)
	}
	return time.Now().In(loc).AddDate(0, 0, offset).Format(time.DateOnly)
}

func raw(token, method, path string, body any, key ...string) (int, []byte, error) {
	var buf bytes.Buffer
	if body != nil {
		switch v := body.(type) {
		case string:
			buf.WriteString(v)
		case []byte:
			buf.Write(v)
		default:
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				return 0, nil, err
			}
		}
	}
	req, err := http.NewRequest(method, baseURL+"/api/v1"+path, &buf)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if len(key) > 0 {
		req.Header.Set("Idempotency-Key", key[0])
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	responses.Add(1)
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return res.StatusCode, b, err
}

func call(t *testing.T, token, method, path string, body any, want int, key ...string) []byte {
	t.Helper()
	code, b, err := raw(token, method, path, body, key...)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	if code != want {
		t.Fatalf("%s %s: got %d, want %d", method, path, code, want)
	}
	if code != 204 && !json.Valid(b) {
		t.Fatalf("%s %s: invalid JSON response", method, path)
	}
	return b
}

func decode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func admin(t *testing.T) string {
	t.Helper()
	if baseURL == "" {
		t.Skip("set E2E_DATABASE_URL to run the real HTTP suite")
	}
	return login(t, "qa@example.test", password)
}

func login(t *testing.T, email, pass string) string {
	t.Helper()
	res := call(t, "", "POST", "/login", map[string]string{"email": email, "password": pass}, 200)
	token := decode[struct{ Token string }](t, res).Token
	if token == "" {
		t.Fatal("missing session token")
	}
	t.Cleanup(func() { _, _, _ = raw(token, "POST", "/logout", nil) })
	return token
}

func account(t *testing.T, adminToken, role string) (string, int64) {
	t.Helper()
	email := fmt.Sprintf("%s@example.test", unique())
	pass := unique()
	b := call(t, adminToken, "POST", "/users", map[string]string{"email": email, "full_name": "QA " + role, "role": role, "password": pass}, 201)
	id := decode[struct{ ID int64 }](t, b).ID
	if id <= 0 {
		t.Fatal("missing account id")
	}
	return login(t, email, pass), id
}
