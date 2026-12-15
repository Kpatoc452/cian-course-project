package e2e

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"cian/internal/entity"
)

type financeCommand struct {
	token, path string
	body        any
	key         string
}

type financeResult struct {
	status int
	data   []byte
	err    error
}

// All workers start together. Keep request order so each response can be
// matched to the specific application, payment or cancellation that won.
func simultaneous(t *testing.T, commands ...financeCommand) []financeResult {
	return runConcurrent(t, nil, commands...)
}

func runConcurrent(t *testing.T, barrier func(), commands ...financeCommand) []financeResult {
	t.Helper()
	goNow := make(chan struct{})
	results := make([]financeResult, len(commands))
	var wg sync.WaitGroup
	for i, c := range commands {
		wg.Go(func() {
			<-goNow
			status, data, err := raw(c.token, "POST", c.path, c.body, c.key)
			results[i] = financeResult{status, data, err}
		})
	}
	close(goNow)
	if barrier != nil {
		barrier()
	}
	wg.Wait()
	for i, r := range results {
		if r.err != nil {
			t.Fatalf("POST %s: %v", commands[i].path, r.err)
		}
	}
	return results
}

func TestFinance(t *testing.T) {
	a := admin(t)
	owner, ownerID := account(t, a, "LANDLORD")
	tenant, tenantID := account(t, a, "TENANT")
	otherOwner, _ := account(t, a, "LANDLORD")
	stranger, _ := account(t, a, "TENANT")

	apartment := func(t *testing.T) int64 {
		t.Helper()
		in := entity.ApartmentDetails{City: "Омск", Address: "Мира " + unique(), AreaM2: 45, Rooms: 2}
		return decode[entity.Apartment](t, call(t, owner, "POST", "/apartments", in, 201)).ID
	}
	publish := func(t *testing.T, flat int64, kind string, rate int64) int64 {
		t.Helper()
		in := entity.ListingTerms{ApartmentID: flat, RentalType: kind, RateKopecks: rate}
		listing := decode[entity.Listing](t, call(t, owner, "POST", "/listings", in, 201))
		call(t, owner, "POST", fmt.Sprintf("/listings/%d/publish", listing.ID), nil, 200)
		return listing.ID
	}
	apply := func(t *testing.T, listing int64, from, to string) string {
		t.Helper()
		in := entity.ApplicationTerms{ListingID: listing, StartDate: from, EndDate: to}
		app := decode[entity.Application](t, call(t, tenant, "POST", "/applications", in, 201))
		return fmt.Sprintf("/applications/%d", app.ID)
	}
	accept := func(t *testing.T, app string) string {
		t.Helper()
		c := decode[entity.Contract](t, call(t, owner, "POST", app+"/accept", nil, 201))
		if c.Status != "CONFIRMED" || c.ID < 1 || c.LandlordID != ownerID || c.TenantID != tenantID {
			t.Fatalf("unexpected contract %+v", c)
		}
		return fmt.Sprintf("/contracts/%d", c.ID)
	}
	book := func(t *testing.T) string {
		t.Helper()
		id := publish(t, apartment(t), "SHORT_TERM", 300_000)
		return accept(t, apply(t, id, day(10), day(13)))
	}
	report := func(t *testing.T, path string, total, paid, voided int64) entity.Report {
		t.Helper()
		r := decode[entity.Report](t, call(t, tenant, "GET", path+"/report", nil, 200))
		if fmt.Sprintf("/contracts/%d", r.ContractID) != path || r.TotalKopecks != total || r.PaidKopecks != paid || r.BalanceKopecks != total-paid || r.OverdueKopecks != 0 || r.VoidedKopecks != voided {
			t.Fatalf("report %+v, want total=%d paid=%d voided=%d", r, total, paid, voided)
		}
		return r
	}
	cash := func(amount int64) entity.PaymentDetails {
		return entity.PaymentDetails{AmountKopecks: amount, Method: "CASH", Reference: unique()}
	}
	payments := func(t *testing.T, path string) []entity.Payment {
		t.Helper()
		return decode[[]entity.Payment](t, call(t, tenant, "GET", path+"/payments", nil, 200))
	}

	t.Run("foreign contracts and invalid payments", func(t *testing.T) {
		path := book(t)
		for _, suffix := range []string{"", "/accruals", "/report", "/payments"} {
			for _, who := range []string{stranger, otherOwner} {
				call(t, who, "GET", path+suffix, nil, 404)
			}
			call(t, a, "GET", path+suffix, nil, 403)
		}
		for _, suffix := range []string{"/cancel", "/complete"} {
			call(t, tenant, "POST", path+suffix, nil, 403)
			call(t, otherOwner, "POST", path+suffix, nil, 404)
		}
		call(t, tenant, "POST", path+"/payments", cash(1), 403, unique())
		call(t, otherOwner, "POST", path+"/payments", cash(1), 404, unique())
		call(t, owner, "POST", path+"/payments", cash(1), 422)
		for _, in := range []entity.PaymentDetails{cash(-1), cash(0), {AmountKopecks: 1, Method: "CASH", Reference: "  "}, {AmountKopecks: 1, Method: "CRYPTO", Reference: "abc"}} {
			call(t, owner, "POST", path+"/payments", in, 422, unique())
		}
		call(t, owner, "POST", path+"/payments", cash(900001), 409, unique())
		if len(payments(t, path)) != 0 {
			t.Fatal("failed requests persisted payments")
		}
		report(t, path, 900000, 0, 0)
	})

	t.Run("adjacent periods and cancellation release", func(t *testing.T) {
		id := publish(t, apartment(t), "SHORT_TERM", 300000)
		app := apply(t, id, day(30), day(33))
		path := accept(t, app)
		next := accept(t, apply(t, id, day(33), day(34)))
		report(t, next, 300000, 0, 0)
		in := entity.ApplicationTerms{ListingID: id, StartDate: day(32), EndDate: day(33)}
		call(t, tenant, "POST", "/applications", in, 409)
		call(t, owner, "POST", path+"/cancel", nil, 200)
		report(t, path, 0, 0, 900000)
		call(t, owner, "POST", path+"/cancel", nil, 409)
		call(t, owner, "POST", path+"/payments", cash(1), 409, unique())
		replay := decode[entity.Contract](t, call(t, owner, "POST", app+"/accept", nil, 200))
		if replay.Status != "CANCELLED" || fmt.Sprintf("/contracts/%d", replay.ID) != path {
			t.Fatalf("cancelled acceptance retried: %+v", replay)
		}
		replacement := accept(t, apply(t, id, in.StartDate, in.EndDate))
		report(t, replacement, 300000, 0, 0)
	})

	t.Run("leap month anchor partial month FIFO and report range", func(t *testing.T) {
		now, err := time.Parse(time.DateOnly, day(0))
		if err != nil {
			t.Fatal(err)
		}
		y := now.Year() + 2
		for time.Date(y, 3, 0, 0, 0, 0, 0, time.UTC).Day() != 29 {
			y++
		}
		date := func(md string) string { return fmt.Sprintf("%04d-%s", y, md) }
		id := publish(t, apartment(t), "LONG_TERM", 3000000)
		path := accept(t, apply(t, id, date("01-31"), date("04-10")))
		for _, amount := range []int64{2000000, 1500000, 500000} {
			p := cash(amount)
			p.Method = "BANK_TRANSFER"
			call(t, owner, "POST", path+"/payments", p, 201, unique())
		}
		rows := decode[[]entity.Accrual](t, call(t, tenant, "GET", path+"/accruals", nil, 200))
		if len(rows) != 3 {
			t.Fatalf("expected 3 accruals, got %+v", rows)
		}
		boundaries := []string{"01-31", "02-29", "03-31", "04-10"}
		for i, r := range rows {
			if r.StartDate != date(boundaries[i]) || r.EndDate != date(boundaries[i+1]) || r.DueDate != r.StartDate || r.AmountKopecks != []int64{3000000, 3000000, 1000000}[i] || r.PaidKopecks != []int64{3000000, 1000000, 0}[i] {
				t.Fatalf("accrual %d: %+v", i, r)
			}
		}
		expected := report(t, path, 7000000, 4000000, 0)
		rangeReports := func(who, from, to string) []entity.Report {
			return decode[[]entity.Report](t, call(t, who, "GET", "/reports?from="+date(from)+"&to="+date(to), nil, 200))
		}
		if got := rangeReports(owner, "01-31", "02-01"); len(got) != 1 || got[0] != expected {
			t.Fatalf("period report %+v", got)
		}
		if len(rangeReports(tenant, "01-30", "01-31")) != 0 || len(rangeReports(stranger, "01-31", "02-01")) != 0 {
			t.Fatal("report leaked outside date or account")
		}
		call(t, tenant, "GET", "/reports?from="+date("01-31")+"&to="+date("01-31"), nil, 422)
	})

	t.Run("parallel acceptance of the same application", func(t *testing.T) {
		id := publish(t, apartment(t), "SHORT_TERM", 300000)
		app := apply(t, id, day(60), day(63))
		cmd := financeCommand{token: owner, path: app + "/accept"}
		responses := simultaneous(t, cmd, cmd, cmd, cmd)
		created := 0
		var first entity.Contract
		for i, r := range responses {
			if r.status == 201 {
				created++
			} else if r.status != 200 {
				t.Fatalf("unexpected status %d", r.status)
			}
			c := decode[entity.Contract](t, r.data)
			if i == 0 {
				first = c
			}
			if c.ID <= 0 || c != first {
				t.Fatalf("different contracts: %+v vs %+v", first, c)
			}
		}
		if created != 1 {
			t.Fatalf("created %d contracts", created)
		}
		report(t, fmt.Sprintf("/contracts/%d", first.ID), 900000, 0, 0)
	})

	t.Run("overlap between monthly and daily listings rolls back loser", func(t *testing.T) {
		flat := apartment(t)
		short := publish(t, flat, "SHORT_TERM", 300000)
		long := publish(t, flat, "LONG_TERM", 3000000)
		apps := []string{apply(t, short, day(80), day(83)), apply(t, long, day(82), day(110))}
		results := runConcurrent(t, bookingBarrier(t, flat), financeCommand{token: owner, path: apps[0] + "/accept"}, financeCommand{token: owner, path: apps[1] + "/accept"})
		if results[0].status == 409 {
			slices.Reverse(results)
			slices.Reverse(apps)
		}
		if results[0].status != 201 || results[1].status != 409 {
			t.Fatalf("accept statuses %d %d", results[0].status, results[1].status)
		}
		winner := decode[entity.Contract](t, results[0].data)
		list := decode[[]entity.Contract](t, call(t, tenant, "GET", "/contracts?limit=100", nil, 200))
		count := 0
		for _, c := range list {
			if c.ApartmentID == flat {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("expected one contract after conflict, got %d", count)
		}
		call(t, owner, "POST", fmt.Sprintf("/contracts/%d/cancel", winner.ID), nil, 200)
		accept(t, apps[1])
	})

	t.Run("parallel withdrawal and acceptance", func(t *testing.T) {
		id := publish(t, apartment(t), "SHORT_TERM", 300000)
		app := apply(t, id, day(40), day(43))
		r := simultaneous(t, financeCommand{token: owner, path: app + "/accept"}, financeCommand{token: tenant, path: app + "/withdraw"})
		switch {
		case r[0].status == 201 && r[1].status == 409:
			c := decode[entity.Contract](t, r[0].data)
			report(t, fmt.Sprintf("/contracts/%d", c.ID), 900000, 0, 0)
		case r[0].status == 409 && r[1].status == 200:
			call(t, owner, "POST", app+"/accept", nil, 409)
		default:
			t.Fatalf("accept %d, withdraw %d", r[0].status, r[1].status)
		}
	})

	t.Run("parallel payment retries and changed input", func(t *testing.T) {
		path := book(t)
		key := unique()
		p := cash(600000)
		cmd := financeCommand{token: owner, path: path + "/payments", body: p, key: key}
		r := simultaneous(t, cmd, cmd, cmd, cmd)
		count := 0
		rows := payments(t, path)
		if len(rows) != 1 {
			t.Fatalf("got %d payments", len(rows))
		}
		for _, response := range r {
			if response.status == 201 {
				count++
			} else if response.status != 200 {
				t.Fatalf("unexpected status %d", response.status)
			}
			if decode[entity.Payment](t, response.data).ID != rows[0].ID {
				t.Fatal("retry returned a different payment")
			}
		}
		if count != 1 {
			t.Fatalf("got %d creations", count)
		}
		p.AmountKopecks = 100
		call(t, owner, "POST", path+"/payments", p, 409, key)
		call(t, owner, "POST", path+"/payments", p, 409, unique())
		report(t, path, 900000, 600000, 0)
	})

	t.Run("concurrent overpayment and exact final balance", func(t *testing.T) {
		path := book(t)
		charge := func() financeCommand {
			return financeCommand{token: owner, path: path + "/payments", body: cash(600000), key: unique()}
		}
		results := simultaneous(t, charge(), charge())
		if results[0].status == 409 {
			slices.Reverse(results)
		}
		if results[0].status != 201 || results[1].status != 409 {
			t.Fatalf("payment codes %d, %d", results[0].status, results[1].status)
		}
		report(t, path, 900000, 600000, 0)
		call(t, owner, "POST", path+"/payments", cash(300000), 201, unique())
		call(t, owner, "POST", path+"/payments", cash(1), 409, unique())
		call(t, owner, "POST", path+"/cancel", nil, 409)
		call(t, owner, "POST", path+"/complete", nil, 409)
		report(t, path, 900000, 900000, 0)
		if len(payments(t, path)) != 2 {
			t.Fatal("unexpected number of payments")
		}
	})

	t.Run("payment and cancellation serialize", func(t *testing.T) {
		path := book(t)
		r := simultaneous(t, financeCommand{token: owner, path: path + "/payments", body: cash(1), key: unique()}, financeCommand{token: owner, path: path + "/cancel"})
		switch {
		case r[0].status == 201 && r[1].status == 409:
			report(t, path, 900000, 1, 0)
		case r[0].status == 409 && r[1].status == 200:
			report(t, path, 0, 0, 900000)
			if len(payments(t, path)) != 0 {
				t.Fatal("cancelled contract has payments")
			}
		default:
			t.Fatalf("payment %d, cancel %d", r[0].status, r[1].status)
		}
	})
}
