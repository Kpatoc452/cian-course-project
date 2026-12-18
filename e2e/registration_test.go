package e2e

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"cian/internal/auth"
	"cian/internal/entity"
)

func TestPublicRegistration(t *testing.T) {
	if baseURL == "" {
		t.Skip("set E2E_DATABASE_URL to run the real HTTP suite")
	}
	for _, role := range []string{entity.RoleTenant, entity.RoleLandlord} {
		t.Run(role, func(t *testing.T) {
			email := unique() + "@example.test"
			credentials := auth.Credentials{Email: email, Password: unique()}
			input := auth.Registration{Credentials: credentials, Role: role, FullName: "  Иван Петров  "}
			input.Email = " " + strings.ToUpper(email) + " "
			data := call(t, "", "POST", "/register", input, 201)
			fields := decode[map[string]json.RawMessage](t, data)
			for _, key := range []string{"id", "email", "full_name", "role", "blocked"} {
				if _, ok := fields[key]; !ok {
					t.Fatalf("missing public user field %s", key)
				}
				delete(fields, key)
			}
			if len(fields) != 0 || bytes.Contains(data, []byte(credentials.Password)) {
				t.Fatal("registration exposed credentials or returned extra fields")
			}
			user := decode[entity.User](t, data)
			if user.ID < 1 || user.Email != email || user.FullName != "Иван Петров" || user.Role != role || user.Blocked {
				t.Fatal("unexpected registered user")
			}
			input.Email = email
			input.Password = unique()
			call(t, "", "POST", "/register", input, 409)
			call(t, "", "POST", "/login", input.Credentials, 401)
			token := login(t, email, credentials.Password)
			call(t, token, "GET", "/listings", nil, 200)
			want := 403
			if role == entity.RoleLandlord {
				want = 200
			}
			call(t, token, "GET", "/apartments", nil, want)
			call(t, token, "GET", "/users", nil, 403)
			call(t, token, "POST", "/users", input, 403)
		})
	}
}

func TestPublicRegistrationRejectsPrivileges(t *testing.T) {
	root := admin(t)
	input := auth.Registration{
		Credentials: auth.Credentials{Email: unique() + "@example.test", Password: unique()},
		Role:        entity.RoleAdmin, FullName: "Test Admin",
	}
	call(t, "", "POST", "/users", input, 401)
	call(t, "", "POST", "/register", input, 422)
	call(t, root, "POST", "/register", input, 422)
	call(t, "", "POST", "/login", input.Credentials, 401)
	call(t, "", "POST", "/register", map[string]any{
		"email": input.Email, "password": input.Password, "full_name": input.FullName,
		"role": entity.RoleTenant, "blocked": false,
	}, 400)
	call(t, root, "POST", "/users", input, 201)
	token := login(t, input.Email, input.Password)
	call(t, token, "GET", "/users", nil, 200)
}
