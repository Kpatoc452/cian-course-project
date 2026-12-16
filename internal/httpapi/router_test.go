package httpapi

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"cian/internal/core"
	"cian/internal/entity"
)

func TestStrictJSON(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", "{", "{} {}", `{"rooms":"2"}`, `{"landlord_id":7}`} {
		q := request{Request: httptest.NewRequest("POST", "/apartments", strings.NewReader(raw))}
		if _, err := body[entity.ApartmentDetails](q); !errors.Is(err, errJSON) {
			t.Errorf("%q accepted: %v", raw, err)
		}
	}
}

func TestListingParameters(t *testing.T) {
	for _, query := range []string{"limit=0", "limit=101", "offset=-1", "limit=2&limit=3", "city=a%00b", "rooms=0", "max_rate_kopecks=none", "min_rate_kopecks=-1"} {
		q := request{Request: httptest.NewRequest("GET", "/listings?"+query, nil)}
		err := q.parse()
		if err == nil {
			_, err = q.filter()
		}
		if !errors.Is(err, core.ErrInvalid) {
			t.Errorf("accepted %q: %v", query, err)
		}
	}
	q := request{Request: httptest.NewRequest("GET", "/listings?rooms=2&city=Omsk&max_rate_kopecks=50000&offset=2", nil)}
	if err := q.parse(); err != nil {
		t.Fatal(err)
	}
	f, err := q.filter()
	want := core.Filter{Page: core.Page{Limit: 20, Offset: 2}, Rooms: 2, City: "Omsk", MaxRate: 50000}
	if err != nil || f != want {
		t.Errorf("got %+v (%v), want %+v", f, err, want)
	}
}
