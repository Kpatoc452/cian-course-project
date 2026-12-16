package e2e

import (
	"cian/internal/entity"
	"fmt"
	"testing"
)

func TestCatalogDeletionAndOrdering(t *testing.T) {
	root := admin(t)
	owner, _ := account(t, root, "LANDLORD")
	other, _ := account(t, root, "LANDLORD")
	tenant, _ := account(t, root, "TENANT")
	city := "QA" + unique()
	apt := decode[entity.Apartment](t, call(t, owner, "POST", "/apartments", entity.ApartmentDetails{City: city, Address: "Лесная, 1", Rooms: 1, AreaM2: 38}, 201))
	path := fmt.Sprintf("/apartments/%d", apt.ID)
	if decode[entity.Apartment](t, call(t, owner, "GET", path, nil, 200)) != apt {
		t.Fatal("apartment mismatch")
	}
	call(t, other, "GET", path, nil, 404)
	call(t, other, "DELETE", path, nil, 404)
	call(t, tenant, "DELETE", path, nil, 403)
	call(t, owner, "DELETE", path, "{}", 400)
	var ids []int64
	for _, rate := range []int64{150000, 320000, 150000} {
		l := decode[entity.Listing](t, call(t, owner, "POST", "/listings", entity.ListingTerms{ApartmentID: apt.ID, RentalType: "SHORT_TERM", RateKopecks: rate}, 201))
		ids = append(ids, l.ID)
	}
	call(t, owner, "DELETE", path, nil, 409)
	query := "/listings?city=" + city + "&limit=1&sort="
	for sort, want := range map[string]int64{"rate_asc": ids[2], "rate_asc&offset=1": ids[0], "oldest": ids[0], "newest": ids[2], "rate_desc": ids[1]} {
		rows := decode[[]entity.Listing](t, call(t, owner, "GET", query+sort, nil, 200))
		if len(rows) != 1 || rows[0].ID != want {
			t.Fatalf("sort %s: %+v", sort, rows)
		}
	}
	call(t, owner, "GET", query+"unknown", nil, 422)
	for _, id := range ids {
		listing := fmt.Sprintf("/listings/%d", id)
		call(t, other, "DELETE", listing, nil, 404)
		call(t, owner, "DELETE", listing, nil, 204)
		call(t, owner, "GET", listing, nil, 404)
	}
	call(t, owner, "DELETE", path, nil, 204)
	call(t, owner, "DELETE", path, nil, 404)
}
