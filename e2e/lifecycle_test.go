package e2e

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Only populated for the disposable database created by TestMain.
var fixtureURL string

func TestLifecycle(t *testing.T) {
	if fixtureURL == "" {
		t.Skip("requires isolated E2E_DATABASE_URL mode")
	}
	root := admin(t)
	owner, _ := account(t, root, "LANDLORD")
	tenant, _ := account(t, root, "TENANT")
	ctx := t.Context()
	db, err := pgx.Connect(ctx, fixtureURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(context.Background())
	postID := func(token, path string, in any) int64 {
		t.Helper()
		return decode[reviewResource](t, call(t, token, "POST", path, in, 201)).ID
	}
	apt := postID(owner, "/apartments", map[string]any{"city": "QA" + unique(), "address": "Лесная, 1", "rooms": 2, "area_m2": 45})
	listing := postID(owner, "/listings", map[string]any{"apartment_id": apt, "rental_type": "SHORT_TERM", "rate_kopecks": 300000})
	call(t, owner, "POST", fmt.Sprintf("/listings/%d/publish", listing), nil, 200)
	app := postID(tenant, "/applications", map[string]any{"listing_id": listing, "start_date": day(2), "end_date": day(5)})
	accept := fmt.Sprintf("/applications/%d/accept", app)
	t.Run("audit_failure_rolls_back_acceptance", func(t *testing.T) {
		// Inject a server failure after application, contract and accrual writes.
		_, err := db.Exec(ctx, "ALTER TABLE audit_events ADD CONSTRAINT e2e_audit_failure CHECK (action <> 'CONTRACT_CONFIRMED') NOT VALID")
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.Exec(ctx, "ALTER TABLE audit_events DROP CONSTRAINT e2e_audit_failure"); err != nil {
				t.Fatal(err)
			}
		}()
		code, _, err := raw(owner, "POST", accept, nil)
		if err != nil {
			t.Fatal(err)
		}
		var ok bool
		err = db.QueryRow(ctx, `SELECT a.status='SUBMITTED'
 AND NOT EXISTS(SELECT FROM contracts c WHERE c.application_id=a.id)
 AND NOT EXISTS(SELECT FROM audit_events e WHERE e.entity_type='application' AND e.entity_id=a.id AND e.action='APPLICATION_ACCEPTED')
 FROM applications a WHERE a.id=$1`, app).Scan(&ok)
		if err != nil || !ok {
			t.Fatalf("rollback incomplete: %v", err)
		}
		t.Log("rollback verified: SUBMITTED, no contract, no acceptance event")
		if code != 500 {
			t.Errorf("internal audit failure returned HTTP %d instead of 500", code)
		}
	})
	id := postID(owner, accept, nil)
	reviewInput := map[string]any{"contract_id": id, "rating": 5, "comment": " Прекрасно "}
	call(t, tenant, "POST", "/reviews", reviewInput, 409)
	path := fmt.Sprintf("/contracts/%d", id)
	t.Run("database_integrity", func(t *testing.T) {
		for _, test := range []struct{ sql, code string }{
			{"INSERT INTO reviews(contract_id,rating,comment) VALUES ($1,5,'Early')", "23514"},
			{"UPDATE contracts SET end_date=end_date+1 WHERE id=$1", "23514"},
			{"INSERT INTO accruals(contract_id,start_date,end_date,amount_kopecks) SELECT id,start_date,end_date,1 FROM contracts WHERE id=$1", "23P01"},
			{"DELETE FROM contracts WHERE id=$1", "23503"},
		} {
			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx, test.sql, id)
			if e := tx.Rollback(ctx); e != nil {
				t.Fatal(e)
			}
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.Code != test.code {
				t.Errorf("%s: expected %s, got %v", test.sql, test.code, err)
			}
		}
	})
	t.Run("audit_failure_rolls_back_payment_and_key", func(t *testing.T) {
		if _, err := db.Exec(ctx, "ALTER TABLE audit_events ADD CONSTRAINT e2e_payment_failure CHECK (action <> 'PAYMENT_RECORDED') NOT VALID"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := db.Exec(ctx, "ALTER TABLE audit_events DROP CONSTRAINT e2e_payment_failure"); err != nil {
				t.Fatal(err)
			}
		}()
		key := unique()
		call(t, owner, "POST", path+"/payments", map[string]any{"amount_kopecks": 1, "method": "CASH", "reference": unique()}, 500, key)
		var ok bool
		err := db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM payments WHERE contract_id=$1)
		  AND NOT EXISTS(SELECT FROM payment_keys WHERE idempotency_key=$2)`, id, key).Scan(&ok)
		if err != nil || !ok {
			t.Fatalf("payment rollback incomplete: %v", err)
		}
	})
	// The real server rejects historical applications. Move only this fixture's
	// dates into the past atomically to exercise the actual end-of-term endpoints.
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		for _, stmt := range []string{
			"UPDATE applications SET start_date=start_date-6,end_date=end_date-6 WHERE id=(SELECT application_id FROM contracts WHERE id=$1)",
			"UPDATE contracts SET start_date=start_date-6,end_date=end_date-6 WHERE id=$1",
			"UPDATE accruals SET start_date=start_date-6,end_date=end_date-6 WHERE contract_id=$1",
		} {
			tag, e := tx.Exec(ctx, stmt, id)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return fmt.Errorf("expected a single fixture row for %s", stmt)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("overdue_and_completion", func(t *testing.T) {
		report := func(want int64) {
			t.Helper()
			r := decode[map[string]int64](t, call(t, tenant, "GET", path+"/report", nil, 200))
			if r["total_kopecks"] != 900000 || r["overdue_kopecks"] != want || r["balance_kopecks"] != want {
				t.Fatalf("unexpected report %+v", r)
			}
		}
		report(900000)
		call(t, owner, "POST", path+"/cancel", nil, 409)
		for _, amount := range []int64{600000, 300000} {
			call(t, owner, "POST", path+"/complete", nil, 409)
			call(t, owner, "POST", path+"/payments", map[string]any{"amount_kopecks": amount, "method": "CASH", "reference": unique()}, 201, unique())
			if amount == 600000 {
				report(300000)
			}
		}
		report(0)
		call(t, owner, "POST", path+"/complete", nil, 200)
		got := decode[struct{ Status string }](t, call(t, tenant, "GET", path, nil, 200))
		if got.Status != "COMPLETED" {
			t.Fatalf("contract status %s", got.Status)
		}
		call(t, owner, "POST", path+"/complete", nil, 409)
		call(t, owner, "POST", path+"/cancel", nil, 409)
	})
	t.Run("reviews_and_history", func(t *testing.T) {
		checkReviewHistory(t, db, root, owner, tenant, id, reviewInput)
	})
}
