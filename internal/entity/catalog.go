package entity

import (
	"strings"
	"unicode/utf8"
)

const (
	MaxCityLength        = 100
	MaxAddressLength     = 300
	MaxDescriptionLength = 4000
	MaxRooms             = 100
	MaxAreaM2            = 10_000
	MaxRateKopecks       = 1_000_000_000_000
	// A single day in a 31-day month must round to at least one kopeck.
	MinMonthlyRateKopecks = 16
	ShortTerm             = "SHORT_TERM"
	LongTerm              = "LONG_TERM"
	ListingDraft          = "DRAFT"
	ListingPublished      = "PUBLISHED"
	ListingArchived       = "ARCHIVED"
)

type ApartmentDetails struct {
	City        string `json:"city"`
	Address     string `json:"address"`
	Rooms       int    `json:"rooms"`
	AreaM2      int    `json:"area_m2"`
	Description string `json:"description"`
}

type Apartment struct {
	ID         int64 `json:"id"`
	LandlordID int64 `json:"landlord_id"`
	ApartmentDetails
}

type ListingTerms struct {
	ApartmentID int64  `json:"apartment_id"`
	RentalType  string `json:"rental_type"`
	RateKopecks int64  `json:"rate_kopecks"`
}

type Listing struct {
	ID int64 `json:"id"`
	ListingTerms
	Status     string `json:"status"`
	LandlordID int64  `json:"landlord_id"`
	ApartmentDetails
}

func ValidText(value string, min, max int) bool {
	count := utf8.RuneCountInString(value)
	return count >= min && count <= max && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func (d ApartmentDetails) Normalized() ApartmentDetails {
	d.City = strings.TrimSpace(d.City)
	d.Address = strings.TrimSpace(d.Address)
	d.Description = strings.TrimSpace(d.Description)
	return d
}

func (d ApartmentDetails) Valid() bool {
	return ValidText(d.City, 1, MaxCityLength) && ValidText(d.Address, 1, MaxAddressLength) &&
		ValidText(d.Description, 0, MaxDescriptionLength) &&
		d.Rooms > 0 && d.Rooms <= MaxRooms && d.AreaM2 > 0 && d.AreaM2 <= MaxAreaM2
}

func ValidRate(kind string, rate int64) bool {
	return rate <= MaxRateKopecks && (kind == ShortTerm && rate > 0 || kind == LongTerm && rate >= MinMonthlyRateKopecks)
}

func (l Listing) CanTransitionTo(status string) bool {
	return l.Status == ListingDraft && status == ListingPublished ||
		l.Status == ListingPublished && status == ListingArchived
}

func (l Listing) VisibleTo(actor Actor) bool {
	return actor.ID > 0 && (actor.Role == RoleLandlord && actor.ID == l.LandlordID ||
		actor.Role == RoleTenant && l.Status == ListingPublished)
}
