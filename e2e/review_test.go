package e2e

import (
	"fmt"
	"testing"
)

// Use literal wire fields here so a change to the server's JSON tags cannot
// silently change the request or the expectations of this external client.
type reviewResource struct {
	ID     int64 `json:"id"`
	Amount int64 `json:"amount_kopecks"`
}

func TestReview(t *testing.T) {
	root := admin(t)
	owner, _ := account(t, root, "LANDLORD")
	tenant, _ := account(t, root, "TENANT")
	create := func(t *testing.T, actor, path string, in any) int64 {
		t.Helper()
		r := decode[reviewResource](t, call(t, actor, "POST", path, in, 201))
		if r.ID < 1 {
			t.Fatal("missing id")
		}
		return r.ID
	}
	flat := create(t, owner, "/apartments", map[string]any{"city": "QA" + unique(), "address": "Лесная, 1", "rooms": 2, "area_m2": 45})
	listing := create(t, owner, "/listings", map[string]any{"apartment_id": flat, "rental_type": "SHORT_TERM", "rate_kopecks": 100000})
	call(t, owner, "POST", fmt.Sprintf("/listings/%d/publish", listing), nil, 200)
	application := func(t *testing.T, offset int) string {
		t.Helper()
		id := create(t, tenant, "/applications", map[string]any{"listing_id": listing, "start_date": day(offset), "end_date": day(offset + 3)})
		return fmt.Sprintf("/applications/%d/accept", id)
	}
	t.Run("malformed_accept_body", func(t *testing.T) {
		path := application(t, 10)
		code, _, err := raw(owner, "POST", path, "{")
		if err != nil {
			t.Fatal(err)
		}
		rows := decode[[]reviewResource](t, call(t, tenant, "GET", "/contracts", nil, 200))
		if code != 400 || len(rows) != 0 {
			t.Errorf("malformed accept: HTTP %d, contracts=%d, want 400 and no contract", code, len(rows))
		}
	})
	payments := func(t *testing.T, offset int) string {
		t.Helper()
		id := create(t, owner, application(t, offset), nil)
		return fmt.Sprintf("/contracts/%d/payments", id)
	}
	t.Run("secondary_payment_key", func(t *testing.T) {
		path := payments(t, 20)
		key1, key2 := unique(), unique()
		body := map[string]any{"amount_kopecks": 10000, "method": "CASH", "reference": "R1"}
		original := decode[reviewResource](t, call(t, owner, "POST", path, body, 201, key1))
		replay := decode[reviewResource](t, call(t, owner, "POST", path, body, 200, key2))
		if original != replay || original.Amount != 10000 {
			t.Fatalf("invalid replay: %+v then %+v", original, replay)
		}
		body["reference"] = "R2"
		code, _, err := raw(owner, "POST", path, body, key2)
		if err != nil {
			t.Fatal(err)
		}
		rows := decode[[]reviewResource](t, call(t, tenant, "GET", path, nil, 200))
		if code != 409 || len(rows) != 1 || rows[0] != original {
			t.Errorf("changed retry: HTTP %d payments=%+v, want 409 and only original payment", code, rows)
		}
	})
	t.Run("duplicate_amount", func(t *testing.T) {
		path := payments(t, 30)
		code, _, err := raw(owner, "POST", path, `{"amount_kopecks":5000,"amount_kopecks":15000,"reference":"R3","method":"CASH"}`, unique())
		if err != nil {
			t.Fatal(err)
		}
		rows := decode[[]reviewResource](t, call(t, tenant, "GET", path, nil, 200))
		if code != 400 || len(rows) != 0 {
			t.Errorf("ambiguous amount: HTTP %d payments=%+v, want 400 and no payment", code, rows)
		}
	})
}
