package e2e

import (
	"fmt"
	"slices"
	"testing"

	"cian/internal/core"
	"cian/internal/entity"
)

func TestApplicationDecisions(t *testing.T) {
	root := admin(t)
	owner, ownerID := account(t, root, "LANDLORD")
	otherOwner, _ := account(t, root, "LANDLORD")
	tenant, tenantID := account(t, root, "TENANT")
	otherTenant, otherID := account(t, root, "TENANT")
	flat := entity.ApartmentDetails{City: "Омск " + unique(), Address: "Садовая, 7", Rooms: 1, AreaM2: 38}
	apartment := decode[entity.Apartment](t, call(t, owner, "POST", "/apartments", flat, 201))
	in := entity.ListingTerms{ApartmentID: apartment.ID, RentalType: "SHORT_TERM", RateKopecks: 250_000}
	listing := decode[entity.Listing](t, call(t, owner, "POST", "/listings", in, 201))
	path := fmt.Sprintf("/listings/%d", listing.ID)
	request := entity.ApplicationTerms{ListingID: listing.ID, StartDate: day(14), EndDate: day(19)}
	call(t, tenant, "POST", "/applications", request, 404)
	call(t, owner, "POST", path+"/publish", nil, 200)
	call(t, owner, "POST", "/applications", request, 403)
	call(t, root, "GET", "/applications", nil, 403)
	for _, tc := range []struct{ name, start, end string }{
		{"past", day(-5), day(3)}, {"no nights", day(10), day(10)}, {"reversed", day(20), day(10)},
		{"over ten years", day(14), day(4000)}, {"malformed", "2027-02-29", day(1000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := entity.ApplicationTerms{ListingID: listing.ID, StartDate: tc.start, EndDate: tc.end}
			call(t, tenant, "POST", "/applications", bad, 422)
		})
	}
	apply := func(token string, userID, rate int64) entity.Application {
		t.Helper()
		a := decode[entity.Application](t, call(t, token, "POST", "/applications", request, 201))
		if a.ID < 1 || a.Status != "SUBMITTED" || a.TenantID != userID || a.LandlordID != ownerID || a.ApartmentID != apartment.ID || a.RateKopecks != rate || a.ApplicationTerms != request {
			t.Fatalf("bad application: %+v", a)
		}
		return a
	}
	// Two tenants request the same dates at different rates. Neither request occupies the apartment.
	first := apply(tenant, tenantID, 250_000)
	call(t, owner, "PUT", path+"/rate", core.RateInput{RateKopecks: 350_000}, 200)
	second := apply(otherTenant, otherID, 350_000)
	call(t, owner, "POST", path+"/archive", nil, 200)
	call(t, tenant, "POST", "/applications", request, 404)
	checkInbox := func(token string, want ...entity.Application) {
		t.Helper()
		rows := decode[[]entity.Application](t, call(t, token, "GET", "/applications", nil, 200))
		if rows == nil || !slices.Equal(rows, want) {
			t.Fatalf("applications: got %+v, want %+v", rows, want)
		}
	}
	checkInbox(otherOwner)
	checkInbox(owner, second, first)
	checkInbox(tenant, first)
	checkInbox(otherTenant, second)
	a := fmt.Sprintf("/applications/%d", first.ID)
	b := fmt.Sprintf("/applications/%d", second.ID)
	call(t, otherOwner, "POST", a+"/reject", nil, 404)
	call(t, otherTenant, "POST", a+"/withdraw", nil, 404)
	call(t, owner, "POST", a+"/withdraw", nil, 403)
	call(t, tenant, "POST", a+"/reject", nil, 403)
	call(t, tenant, "POST", a+"/withdraw", nil, 200)
	call(t, owner, "POST", b+"/reject", nil, 200)
	first.Status = "WITHDRAWN"
	second.Status = "REJECTED"
	for _, p := range []string{a, b} {
		call(t, owner, "POST", p+"/accept", nil, 409)
		call(t, owner, "POST", p+"/reject", nil, 409)
	}
	call(t, tenant, "POST", a+"/withdraw", nil, 409)
	call(t, otherTenant, "POST", b+"/withdraw", nil, 409)
	checkInbox(owner, second, first)
	checkInbox(tenant, first)
	checkInbox(otherTenant, second)
	if rows := decode[[]entity.Contract](t, call(t, owner, "GET", "/contracts", nil, 200)); len(rows) != 0 {
		t.Fatal("contracts created for closed applications")
	}
}
