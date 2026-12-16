package httpapi

import (
	"net/http"
	"strconv"

	"cian/internal/core"
)

func (rt *router) registerListings(s core.CatalogAPI) {
	rt.empty("DELETE", "/listings/{id}", func(q request) (any, int, error) {
		return nil, http.StatusNoContent, s.DeleteListing(q.Context, q.actor, q.id)
	})
	rt.route("POST", "/listings", create(s.CreateListing))
	rt.route("PUT", "/listings/{id}/rate", update(s.UpdateRate))
	rt.route("GET", "/listings/{id}", byID(s.Listing))
	rt.command("/listings/{id}/publish", byID(s.PublishListing))
	rt.command("/listings/{id}/archive", byID(s.ArchiveListing))
	rt.route("GET", "/listings", func(q request) (any, int, error) {
		f, e := q.filter()
		if e != nil {
			return nil, 0, e
		}
		out, e := s.Listings(q.Context, q.actor, f)
		return out, http.StatusOK, e
	})
}

func (q request) filter() (core.Filter, error) {
	v := q.query
	f := core.Filter{Page: q.page, RentalType: v.Get("rental_type"), City: v.Get("city"), StartDate: v.Get("start_date"), EndDate: v.Get("end_date")}
	f.Sort = v.Get("sort")
	var err error
	if v.Has("rooms") {
		f.Rooms, err = strconv.Atoi(v.Get("rooms"))
		if err != nil || f.Rooms < 1 {
			return f, core.ErrInvalid
		}
	}
	for k, p := range map[string]*int64{"min_rate_kopecks": &f.MinRate, "max_rate_kopecks": &f.MaxRate} {
		if v.Has(k) {
			*p, err = strconv.ParseInt(v.Get(k), decimalBase, int64Bits)
			if err != nil || *p < 1 {
				return f, core.ErrInvalid
			}
		}
	}
	return f, nil
}
