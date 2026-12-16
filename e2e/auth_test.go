package e2e

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"cian/internal/auth"
	"cian/internal/entity"
)

func TestUserSessions(t *testing.T) {
	root := admin(t)
	email := "catalog-" + unique() + "@example.test"
	password := "Secret-" + unique()
	credentials := auth.Credentials{Email: email, Password: password}
	registration := auth.Registration{Credentials: credentials, Role: "TENANT", FullName: "  Иван Петров  "}
	for _, tc := range []struct {
		field, value string
	}{
		{"email", "bad address"}, {"role", "VISITOR"}, {"password", "1234567"},
		{"password", strings.Repeat("я", 37)}, {"full_name", "  "},
	} {
		t.Run("invalid "+tc.field, func(t *testing.T) {
			in := map[string]string{"email": email, "role": "TENANT", "password": password, "full_name": "Иван Петров"}
			in[tc.field] = tc.value
			call(t, root, "POST", "/users", in, 422)
		})
	}
	registration.Email = " " + strings.ToUpper(email) + " "
	data := call(t, root, "POST", "/users", registration, 201)
	u := decode[entity.User](t, data)
	if u.ID < 1 || u.FullName != "Иван Петров" || u.Email != email || u.Blocked || u.Role != "TENANT" || bytes.Contains(data, []byte("password")) {
		t.Fatal("incorrect user details or password exposed")
	}
	registration.Email = email
	call(t, root, "POST", "/users", registration, 409)
	call(t, "", "POST", "/login", auth.Credentials{Email: email, Password: "incorrect"}, 401)
	login := func() string {
		t.Helper()
		session := decode[auth.Session](t, call(t, "", "POST", "/login", credentials, 200))
		if session.User != u || session.Token == "" || session.ExpiresAt.IsZero() {
			t.Fatal("incorrect login response")
		}
		return session.Token
	}
	first, second := login(), login()
	if first == second {
		t.Fatal("separate sessions share a token")
	}
	path := fmt.Sprintf("/users/%d", u.ID)
	block := map[string]bool{"blocked": true}
	call(t, "", "GET", "/users", nil, 401)
	call(t, first, "GET", "/users", nil, 403)
	call(t, first, "GET", "/audit", nil, 403)
	call(t, first, "POST", "/users", registration, 403)
	call(t, first, "PATCH", path, block, 403)
	call(t, root, "PATCH", path, map[string]any{"blocked": nil}, 422)
	call(t, first, "GET", "/listings", nil, 200)
	if !decode[entity.User](t, call(t, root, "PATCH", path, block, 200)).Blocked {
		t.Fatal("block not applied")
	}
	call(t, "", "POST", "/login", credentials, 401)
	for _, token := range []string{first, second} {
		call(t, token, "GET", "/listings", nil, 401)
	}
	block["blocked"] = false
	if decode[entity.User](t, call(t, root, "PATCH", path, block, 200)).Blocked {
		t.Fatal("unblock not applied")
	}
	for _, token := range []string{first, second} {
		call(t, token, "GET", "/listings", nil, 401)
	}
	third := login()
	call(t, third, "POST", "/logout", nil, 204)
	call(t, third, "GET", "/listings", nil, 401)
	audit := call(t, root, "GET", "/audit?limit=100", nil, 200)
	for _, s := range []string{password, first, second, third, root} {
		if bytes.Contains(audit, []byte(s)) {
			t.Fatal("credentials in audit")
		}
	}
}
