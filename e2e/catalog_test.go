package e2e

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"cian/internal/core"
	"cian/internal/entity"
)

func TestCatalog(t *testing.T) {
	root := admin(t)
	owner, ownerID := account(t, root, "LANDLORD")
	other, _ := account(t, root, "LANDLORD")
	tenant, _ := account(t, root, "TENANT")
	city := "Москва " + unique()
	flat := entity.ApartmentDetails{City: city, Address: "  Мира, 1  ", Rooms: 2, AreaM2: 50}
	call(t, root, "POST", "/apartments", flat, 403)
	call(t, tenant, "POST", "/apartments", flat, 403)
	call(t, tenant, "GET", "/apartments", nil, 403)
	call(t, owner, "POST", "/apartments", map[string]any{"landlord_id": ownerID}, 400)
	for _, rooms := range []int{-1, 0, 101} {
		bad := flat
		bad.Rooms = rooms
		call(t, owner, "POST", "/apartments", bad, 422)
	}
	apt := decode[entity.Apartment](t, call(t, owner, "POST", "/apartments", flat, 201))
	if apt.ID < 1 || apt.LandlordID != ownerID || apt.Address != "Мира, 1" {
		t.Fatalf("bad apartment: %+v", apt)
	}
	aptPath := fmt.Sprintf("/apartments/%d", apt.ID)
	flat.Address = "Мира, 2"
	call(t, other, "PUT", aptPath, flat, 404)
	if rows := decode[[]entity.Apartment](t, call(t, other, "GET", "/apartments", nil, 200)); len(rows) != 0 {
		t.Fatal("foreign apartment in landlord inventory")
	}
	call(t, owner, "PUT", aptPath, flat, 200)
	if rows := decode[[]entity.Apartment](t, call(t, owner, "GET", "/apartments", nil, 200)); len(rows) != 1 || rows[0].ApartmentDetails != flat {
		t.Fatalf("apartment not updated: %+v", rows)
	}
	short := entity.ListingTerms{ApartmentID: apt.ID, RentalType: "SHORT_TERM", RateKopecks: 300_000}
	call(t, other, "POST", "/listings", short, 404)
	call(t, tenant, "POST", "/listings", short, 403)
	for _, bad := range []entity.ListingTerms{
		{ApartmentID: apt.ID, RentalType: "SHORT_TERM", RateKopecks: 0},
		{ApartmentID: apt.ID, RentalType: "LONG_TERM", RateKopecks: 15},
		{ApartmentID: apt.ID, RentalType: "INVALID", RateKopecks: 100},
	} {
		call(t, owner, "POST", "/listings", bad, 422)
	}
	draft := func(in entity.ListingTerms) entity.Listing {
		t.Helper()
		l := decode[entity.Listing](t, call(t, owner, "POST", "/listings", in, 201))
		if l.ID < 1 || l.Status != "DRAFT" || l.ListingTerms != in || l.ApartmentDetails != flat {
			t.Fatalf("bad draft: %+v", l)
		}
		return l
	}
	current := draft(short)
	path := fmt.Sprintf("/listings/%d", current.ID)
	call(t, tenant, "GET", path, nil, 404)
	call(t, other, "POST", path+"/publish", nil, 404)
	call(t, owner, "POST", path+"/archive", nil, 409)
	call(t, owner, "POST", path+"/publish", nil, 200)
	call(t, owner, "DELETE", path, nil, 409)
	call(t, owner, "POST", path+"/publish", nil, 409)
	call(t, other, "GET", path, nil, 404)
	call(t, other, "POST", path+"/archive", nil, 404)
	call(t, owner, "PUT", path+"/rate", core.RateInput{RateKopecks: -1}, 422)
	call(t, other, "PUT", path+"/rate", core.RateInput{RateKopecks: 100}, 404)
	current.Status = "PUBLISHED"
	if got := decode[entity.Listing](t, call(t, tenant, "GET", path, nil, 200)); got != current {
		t.Fatalf("bad listing: %+v", got)
	}
	next := draft(short)
	publishNext := fmt.Sprintf("/listings/%d/publish", next.ID)
	call(t, owner, "POST", publishNext, nil, 409)
	monthly := draft(entity.ListingTerms{ApartmentID: apt.ID, RentalType: "LONG_TERM", RateKopecks: 3_000_000})
	call(t, owner, "POST", fmt.Sprintf("/listings/%d/publish", monthly.ID), nil, 200)
	search := "/listings?city=" + url.QueryEscape(strings.ToLower(city))
	for _, tc := range []struct {
		name, query string
		ids         []int64
	}{
		{"case insensitive city", "", []int64{monthly.ID, current.ID}},
		{"rooms", "&rooms=1", nil},
		{"inclusive rate bounds", "&min_rate_kopecks=300000&max_rate_kopecks=300000", []int64{current.ID}},
		{"exclusive price", "&max_rate_kopecks=299999", nil},
		{"rental type", "&rental_type=LONG_TERM", []int64{monthly.ID}},
		{"pagination", "&offset=1&limit=1", []int64{current.ID}},
		{"beyond last page", "&offset=2", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := decode[[]entity.Listing](t, call(t, tenant, "GET", search+tc.query, nil, 200))
			ids := make([]int64, len(rows))
			for i, row := range rows {
				ids[i] = row.ID
			}
			if rows == nil || !slices.Equal(ids, tc.ids) {
				t.Fatalf("got %v, want %v", rows, tc.ids)
			}
		})
	}
	for _, query := range []string{"limit=0", "offset=-1", "rooms=101", "rooms=1&rooms=2", "min_rate_kopecks=3&max_rate_kopecks=2", "rental_type=BAD", "start_date=" + day(10), "end_date=" + day(20)} {
		call(t, tenant, "GET", "/listings?"+query, nil, 422)
	}
	call(t, owner, "POST", path+"/archive", nil, 200)
	call(t, tenant, "GET", path, nil, 404)
	call(t, owner, "POST", path+"/publish", nil, 409)
	call(t, owner, "PUT", path+"/rate", core.RateInput{RateKopecks: 100}, 409)
	call(t, owner, "POST", publishNext, nil, 200)
	if rows := decode[[]entity.Listing](t, call(t, tenant, "GET", search+"&rental_type=SHORT_TERM", nil, 200)); len(rows) != 1 || rows[0].ID != next.ID {
		t.Fatalf("archive replacement: %+v", rows)
	}
}
