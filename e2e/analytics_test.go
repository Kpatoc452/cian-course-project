package e2e

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Seed historical events only in the database owned by this test process.
// All report results and permissions are checked over real HTTP.
func TestAnalytics(t *testing.T) {
	if fixtureURL == "" {
		t.Skip("requires isolated E2E_DATABASE_URL mode")
	}
	root := admin(t)
	owner, ownerID := account(t, root, "LANDLORD")
	_, otherID := account(t, root, "LANDLORD")
	empty, _ := account(t, root, "LANDLORD")
	tenant, tenantID := account(t, root, "TENANT")
	_, anotherID := account(t, root, "TENANT")
	ctx := t.Context()
	db, err := pgx.Connect(ctx, fixtureURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	id := func(query string, args ...any) int64 {
		t.Helper()
		var result int64
		if err := db.QueryRow(ctx, query+" RETURNING id", args...).Scan(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	createListing := func(landlord int64, kind string, rate int64) (int64, int64) {
		t.Helper()
		flat := id("INSERT INTO apartments(landlord_id,city,address,rooms,area_m2) VALUES($1,'Тула',$2,2,60)", landlord, unique())
		listing := id("INSERT INTO listings(apartment_id,rental_type,rate_kopecks,status) VALUES($1,$2,$3,'PUBLISHED')", flat, kind, rate)
		return flat, listing
	}
	a, la := createListing(ownerID, "SHORT_TERM", 100000)
	b, lb := createListing(ownerID, "LONG_TERM", 300000)
	c, lc := createListing(ownerID, "SHORT_TERM", 100000)
	_, foreign := createListing(otherID, "SHORT_TERM", 500000)
	application := func(listing, user int64, status, start, end, submitted string) int64 {
		t.Helper()
		return id(`INSERT INTO applications(listing_id,tenant_id,status,start_date,end_date,created_at,rate_kopecks)
 SELECT id,$2,$3,$4::text::date,$5::text::date,$6::text::timestamptz,rate_kopecks FROM listings WHERE id=$1`,
			listing, user, status, start, end, submitted)
	}
	contract := func(listing int64, start, end, submitted, status string) int64 {
		t.Helper()
		app := application(listing, tenantID, "ACCEPTED", start, end, submitted)
		return id(`INSERT INTO contracts(application_id,apartment_id,start_date,end_date,status)
 SELECT a.id,l.apartment_id,a.start_date,a.end_date,$2 FROM applications a JOIN listings l ON l.id=a.listing_id WHERE a.id=$1`, app, status)
	}
	charge := func(cid int64, start, end string, amount int64, status string) {
		t.Helper()
		id("INSERT INTO accruals(contract_id,start_date,end_date,amount_kopecks,status) VALUES($1,$2::text::date,$3::text::date,$4,$5)", cid, start, end, amount, status)
	}
	pay := func(cid int64, amount int64, method, stamp string) {
		t.Helper()
		pid := id("INSERT INTO payments(contract_id,amount_kopecks,method,reference,created_at) VALUES($1,$2,$3,$4,$5::text::timestamptz)", cid, amount, method, unique(), stamp)
		if _, err := db.Exec(ctx, "INSERT INTO payment_keys(payment_id,idempotency_key) VALUES($1,$2),($1,$3)", pid, unique(), unique()); err != nil {
			t.Fatal(err)
		}
	}

	// The window is Jan 1–10 Moscow time. A carry-in stay contributes two
	// days of occupancy but no income to the contract cohort.
	const start = "2024-01-01"
	const boundary = "2023-12-31T21:00:00Z"
	const excluded = "2024-01-10T21:00:00Z"
	old := contract(la, "2023-12-30", "2024-01-03", "2023-12-27T10:00:00Z", "COMPLETED")
	charge(old, "2023-12-30", "2024-01-03", 400000, "OPEN")
	pay(old, 400000, "CASH", "2023-12-31T20:59:59Z")
	stay := contract(la, "2024-01-03", "2024-01-06", boundary, "COMPLETED")
	charge(stay, "2024-01-03", "2024-01-06", 300000, "OPEN")
	pay(stay, 100000, "CASH", "2024-01-02T00:00:00Z")
	pay(stay, 200000, "CASH", "2024-01-03T00:00:00Z")
	cancelled := contract(la, "2024-01-06", "2024-01-11", boundary, "CANCELLED")
	charge(cancelled, "2024-01-06", "2024-01-11", 500000, "VOID")
	for _, status := range []string{"SUBMITTED", "REJECTED", "WITHDRAWN"} {
		application(la, anotherID, status, "2024-01-07", "2024-01-09", boundary)
	}
	application(la, anotherID, "REJECTED", "2024-01-15", "2024-01-17", excluded)
	long := contract(lb, start, "2024-03-01", boundary, "CONFIRMED")
	charge(long, start, "2024-02-01", 300000, "OPEN")
	charge(long, "2024-02-01", "2024-03-01", 300000, "OPEN")
	pay(long, 100000, "BANK_TRANSFER", boundary)
	pay(long, 200000, "BANK_TRANSFER", excluded)
	other := contract(foreign, start, "2024-01-03", boundary, "COMPLETED")
	charge(other, start, "2024-01-03", 1000000, "OPEN")
	pay(other, 1000000, "CASH", boundary)

	const window = "?from=2024-01-01&to=2024-01-11"
	const base = "/analytics/"
	check := func(t *testing.T, name, params, want string) {
		t.Helper()
		got := call(t, owner, "GET", base+name+window+params, nil, 200)
		if !reflect.DeepEqual(decode[any](t, got), decode[any](t, []byte(want))) {
			t.Errorf("%s: got %s want %s", name, got, want)
		}
	}
	t.Run("access and validation", func(t *testing.T) {
		for _, role := range []string{tenant, root} {
			call(t, role, "GET", base+"occupancy"+window, nil, 403)
		}
		call(t, "", "GET", base+"occupancy"+window, nil, 401)
		call(t, owner, "GET", base+"missing"+window, nil, 404)
		for _, q := range []string{"", "?from=2024-01-01&to=2024-01-01", window + "&landlord_id=1", window + "&limit=101"} {
			call(t, owner, "GET", base+"occupancy"+q, nil, 422)
		}
		call(t, owner, "POST", base+"refresh", nil, 403)
		call(t, root, "POST", base+"refresh", "{}", 400)
	})
	t.Run("revenue", func(t *testing.T) {
		check(t, "revenue", "", "[]")
		call(t, root, "POST", base+"refresh", nil, 204)
		check(t, "revenue", "", `[{"month":"2024-01-01","method":"BANK_TRANSFER","payment_count":1,"paid_kopecks":100000},
 {"month":"2024-01-01","method":"CASH","payment_count":2,"paid_kopecks":300000}]`)
	})
	cases := []struct{ name, want string }{
		{"occupancy", fmt.Sprintf(`[{"apartment_id":%d,"occupied_days":5,"free_days":5,"occupancy_pct":50},
 {"apartment_id":%d,"occupied_days":10,"free_days":0,"occupancy_pct":100},
 {"apartment_id":%d,"occupied_days":0,"free_days":10,"occupancy_pct":0}]`, a, b, c)},
		{"funnel", fmt.Sprintf(`[{"listing_id":%d,"submitted":1,"accepted":2,"rejected":1,"withdrawn":1,"conversion_pct":40},
 {"listing_id":%d,"submitted":0,"accepted":1,"rejected":0,"withdrawn":0,"conversion_pct":100},
 {"listing_id":%d,"submitted":0,"accepted":0,"rejected":0,"withdrawn":0,"conversion_pct":0}]`, la, lb, lc)},
		{"cancellations", `[{"rental_type":"SHORT_TERM","contracts":2,"cancelled":1,"cancellation_pct":50}]`},
		{"demand", `[{"city":"Тула","rental_type":"LONG_TERM","applications":1,"unique_tenants":1},
 {"city":"Тула","rental_type":"SHORT_TERM","applications":5,"unique_tenants":2}]`},
		{"durations", `[{"rental_type":"SHORT_TERM","completed":1,"avg_days":3,"min_days":3,"max_days":3}]`},
		{"arrears", fmt.Sprintf(`[{"contract_id":%d,"apartment_id":%d,"accrued_kopecks":600000,"paid_kopecks":300000,"balance_kopecks":300000,"overdue_kopecks":300000,"first_overdue_date":"2024-02-01"}]`, long, b)},
		{"performance", fmt.Sprintf(`[{"position":1,"apartment_id":%d,"occupied_days":5,"occupancy_pct":50,"accrued_kopecks":300000,"paid_kopecks":300000,"balance_kopecks":0},
 {"position":1,"apartment_id":%d,"occupied_days":10,"occupancy_pct":100,"accrued_kopecks":600000,"paid_kopecks":300000,"balance_kopecks":300000},
 {"position":2,"apartment_id":%d,"occupied_days":0,"occupancy_pct":0,"accrued_kopecks":0,"paid_kopecks":0,"balance_kopecks":0}]`, a, b, c)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { check(t, tc.name, "", tc.want) })
	}
	t.Run("pagination after ranking", func(t *testing.T) {
		check(t, "performance", "&limit=1&offset=2", fmt.Sprintf(`[{"position":2,"apartment_id":%d,"occupied_days":0,"occupancy_pct":0,"accrued_kopecks":0,"paid_kopecks":0,"balance_kopecks":0}]`, c))
	})
	t.Run("empty portfolio", func(t *testing.T) {
		for _, name := range []string{"occupancy", "funnel", "revenue", "cancellations", "demand", "durations", "arrears", "performance"} {
			rows := decode[[]any](t, call(t, empty, "GET", base+name+window, nil, 200))
			if rows == nil || len(rows) != 0 {
				t.Errorf("%s: expected []", name)
			}
		}
	})
}
