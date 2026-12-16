package httpapi_test

import (
	"bytes"
	"net/http"
	"testing"
	"time"

	"cian/internal/auth"
	"cian/internal/core"
	"cian/internal/entity"
	"cian/internal/httpapi"
	"cian/internal/postgres"
)

func TestRentalAPI(t *testing.T) {
	pool := testPool(t)
	store := postgres.New(pool)
	accounts := auth.New(store)
	const password = "OnlyForThisTest!"
	const adminEmail = "admin@example.test"
	if err := accounts.Bootstrap(t.Context(), adminEmail, password); err != nil {
		t.Fatal(err)
	}
	// Fix the business calendar independently of real session expiration.
	handlerOn := func(day time.Time) http.Handler {
		return httpapi.New(core.NewWithClock(store, func() time.Time { return day }), accounts)
	}
	h := handlerOn(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	login := func(email string) auth.Session {
		t.Helper()
		return decode[auth.Session](t, post("", "/login", auth.Credentials{Email: email, Password: password}).expect(t, h, 200))
	}
	admin := login(adminEmail).Token
	register := func(name, role string) auth.Session {
		t.Helper()
		email := name + "@example.test"
		body := auth.Registration{Credentials: auth.Credentials{Email: email, Password: password}, FullName: name, Role: role}
		data := post(admin, "/users", body).expect(t, h, 201)
		if bytes.Contains(data, []byte("password")) || bytes.Contains(data, []byte(password)) {
			t.Fatal("password exposed in registration response")
		}
		return login(email)
	}
	owner := register("owner", "LANDLORD").Token
	tenant := register("tenant", "TENANT").Token
	outsider := register("stranger", "TENANT")
	flat := entity.ApartmentDetails{City: "Москва", Address: "Лесная, 1", AreaM2: 50, Rooms: 2}
	post("", "/apartments", flat).expect(t, h, 401)
	post(tenant, "/apartments", flat).expect(t, h, 403)
	post(owner, "/apartments", entity.ApartmentDetails{}).expect(t, h, 422)
	apt := decode[entity.Apartment](t, post(owner, "/apartments", flat).expect(t, h, 201))
	publish := func(kind string, rate int64, status int) int64 {
		t.Helper()
		in := entity.ListingTerms{ApartmentID: apt.ID, RentalType: kind, RateKopecks: rate}
		listing := decode[entity.Listing](t, post(owner, "/listings", in).expect(t, h, 201))
		post(owner, resource("listings", listing.ID)+"/publish", nil).expect(t, h, status)
		return listing.ID
	}
	short := publish("SHORT_TERM", 300_000, 200)
	long := publish("LONG_TERM", 3_000_000, 200)
	publish("SHORT_TERM", 400_000, 409)

	apply := func(t *testing.T, id int64, from, to string) request {
		t.Helper()
		in := entity.ApplicationTerms{ListingID: id, StartDate: from, EndDate: to}
		app := decode[entity.Application](t, post(tenant, "/applications", in).expect(t, h, 201))
		return post(owner, resource("applications", app.ID)+"/accept", nil)
	}
	pay := func(path, ref string, amount int64) request {
		r := post(owner, path+"/payments", entity.PaymentDetails{Method: "CASH", Reference: ref, AmountKopecks: amount})
		r.key = "key-" + ref
		return r
	}

	t.Run("overlap across listing types", func(t *testing.T) {
		first := apply(t, short, "2027-06-01", "2027-06-05")
		second := apply(t, long, "2027-06-03", "2027-07-03")
		winner, data := compete(t, h, first, second)
		accepted := decode[entity.Contract](t, data)
		retry := []request{first, second}[winner]
		repeated := decode[entity.Contract](t, retry.expect(t, h, 200))
		if accepted.ID == 0 || repeated.ID != accepted.ID {
			t.Fatalf("invalid replay: %+v then %+v", accepted, repeated)
		}
		path := resource("contracts", accepted.ID)
		for _, subpath := range []string{"", "/accruals", "/payments", "/report"} {
			get(outsider.Token, path+subpath).expect(t, h, 404)
		}
		query := "/listings?start_date=2027-06-03&end_date=2027-06-05"
		if rows := decode[[]entity.Listing](t, get(tenant, query).expect(t, h, 200)); len(rows) != 0 {
			t.Errorf("busy apartment in search: %+v", rows)
		}
		post(owner, path+"/cancel", nil).expect(t, h, 200)
		entries := decode[[]entity.Accrual](t, get(tenant, path+"/accruals").expect(t, h, 200))
		if len(entries) != 1 || entries[0].Status != "VOID" {
			t.Errorf("cancelled schedule: %+v", entries)
		}
		retry.expect(t, h, 200)
		[]request{first, second}[1-winner].expect(t, h, 201)
	})

	t.Run("concurrent payments and replays", func(t *testing.T) {
		accept := apply(t, short, "2026-12-07", "2026-12-10")
		contract := decode[entity.Contract](t, accept.expect(t, h, 201))
		path := resource("contracts", contract.ID)
		a, b := pay(path, "first", 600_000), pay(path, "second", 600_000)
		winner, data := compete(t, h, a, b)
		payment := decode[entity.Payment](t, data)
		pay(path, "final", 300_000).expect(t, h, 201)
		replay := []request{a, b}[winner]
		for _, key := range []string{replay.key, "new-key-same-reference"} {
			replay.key = key
			same := decode[entity.Payment](t, replay.expect(t, h, 200))
			if payment.ID == 0 || same.ID != payment.ID {
				t.Errorf("replay returned different payment: %+v", same)
			}
		}
		pay(path, payment.Reference, 1).expect(t, h, 409)
		payments := decode[[]entity.Payment](t, get(tenant, path+"/payments").expect(t, h, 200))
		if len(payments) != 2 {
			t.Errorf("want two payments, got %+v", payments)
		}
		post(owner, path+"/cancel", nil).expect(t, h, 409)
		complete := post(owner, path+"/complete", nil)
		complete.expect(t, h, 409)
		// 21:00 UTC is midnight in Moscow on the exclusive end date.
		complete.expect(t, handlerOn(time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)), 200)
	})

	t.Run("rollback and monthly FIFO", func(t *testing.T) {
		accept := apply(t, long, "2026-12-10", "2027-02-20")
		ctx := t.Context()
		// Fail the second installment, after the contract has been inserted.
		if _, err := pool.Exec(ctx, "ALTER TABLE accruals ADD CONSTRAINT test_failure CHECK (start_date <> DATE '2027-01-10') NOT VALID"); err != nil {
			t.Fatal(err)
		}
		accept.expect(t, h, 500)
		if _, err := pool.Exec(ctx, "ALTER TABLE accruals DROP CONSTRAINT test_failure"); err != nil {
			t.Fatal(err)
		}
		var ok bool
		err := pool.QueryRow(ctx, `SELECT a.status='SUBMITTED' AND c.id IS NULL
   FROM applications a LEFT JOIN contracts c ON c.application_id=a.id
   WHERE a.start_date=DATE '2026-12-10'`).Scan(&ok)
		if err != nil || !ok {
			t.Fatalf("acceptance partially committed: %v", err)
		}
		contract := decode[entity.Contract](t, accept.expect(t, h, 201))
		path := resource("contracts", contract.ID)
		pay(path, "rent1", 2_000_000).expect(t, h, 201)
		pay(path, "rent2", 2_000_000).expect(t, h, 201)
		entries := decode[[]entity.Accrual](t, get(tenant, path+"/accruals").expect(t, h, 200))
		if len(entries) != 3 || entries[0].PaidKopecks != 3_000_000 || entries[1].PaidKopecks != 1_000_000 || entries[2].PaidKopecks != 0 {
			t.Fatalf("wrong FIFO: %+v", entries)
		}
		report := decode[entity.Report](t, get(tenant, path+"/report").expect(t, h, 200))
		if report.TotalKopecks != 7_071_429 || report.PaidKopecks != 4_000_000 || report.BalanceKopecks != 3_071_429 {
			t.Errorf("wrong report: %+v", report)
		}
		rows := decode[[]entity.Report](t, get(owner, "/reports?from=2026-12-10&to=2026-12-11").expect(t, h, 200))
		if len(rows) != 1 || rows[0] != report {
			t.Errorf("period report %+v differs from contract report %+v", rows, report)
		}
	})

	t.Run("withdrawal and rejection", func(t *testing.T) {
		for _, action := range []struct{ actor, verb string }{{tenant, "/withdraw"}, {owner, "/reject"}} {
			in := entity.ApplicationTerms{ListingID: short, StartDate: "2027-10-10", EndDate: "2027-10-11"}
			app := decode[entity.Application](t, post(tenant, "/applications", in).expect(t, h, 201))
			path := resource("applications", app.ID)
			post(action.actor, path+action.verb, nil).expect(t, h, 200)
			post(owner, path+"/accept", nil).expect(t, h, 409)
		}
	})

	t.Run("snapshot after archive", func(t *testing.T) {
		accept := apply(t, short, "2027-11-01", "2027-11-04")
		update := request{token: owner, method: "PUT", path: resource("listings", short) + "/rate", body: map[string]int64{"rate_kopecks": 400_000}}
		update.expect(t, h, 200)
		offer := decode[entity.Listing](t, get(tenant, resource("listings", short)).expect(t, h, 200))
		if offer.RateKopecks != 400_000 {
			t.Fatalf("rate not changed: %+v", offer)
		}
		post(owner, resource("listings", short)+"/archive", nil).expect(t, h, 200)
		get(tenant, resource("listings", short)).expect(t, h, 404)
		contract := decode[entity.Contract](t, accept.expect(t, h, 201))
		if contract.RateKopecks != 300_000 {
			t.Errorf("wrong rate: %+v", contract)
		}
		report := decode[entity.Report](t, get(tenant, resource("contracts", contract.ID)+"/report").expect(t, h, 200))
		if report.TotalKopecks != 900_000 {
			t.Errorf("wrong charge after rate change: %+v", report)
		}
	})

	t.Run("session revocation and audit", func(t *testing.T) {
		get(tenant, "/audit").expect(t, h, 403)
		get(tenant, "/users").expect(t, h, 403)
		users := get(admin, "/users").expect(t, h, 200)
		if len(decode[[]entity.User](t, users)) != 4 || bytes.Contains(users, []byte("password")) || bytes.Contains(users, []byte(password)) {
			t.Fatal("wrong user list or password exposed")
		}
		change := request{token: admin, method: "PATCH", path: resource("users", outsider.User.ID), body: map[string]bool{"blocked": true}}
		change.expect(t, h, 200)
		get(outsider.Token, "/listings").expect(t, h, 401)
		change.body = map[string]bool{"blocked": false}
		change.expect(t, h, 200)
		get(outsider.Token, "/listings").expect(t, h, 401)
		data := get(admin, "/audit").expect(t, h, 200)
		if !bytes.Contains(data, []byte("USER_BLOCK_CHANGED")) || bytes.Contains(data, []byte(password)) || bytes.Contains(data, []byte(outsider.Token)) {
			t.Error("audit missing block change or leaking credentials")
		}
		post(admin, "/logout", nil).expect(t, h, 204)
		get(admin, "/users").expect(t, h, 401)
	})
}
