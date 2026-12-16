package core

import (
	"context"

	"cian/internal/entity"
)

type RateInput struct {
	RateKopecks int64 `json:"rate_kopecks"`
}

type Filter struct {
	Page
	Sort                                 string
	RentalType, City, StartDate, EndDate string
	Rooms                                int
	MinRate, MaxRate                     int64
}

type CatalogAPI interface {
	CreateApartment(context.Context, entity.Actor, entity.ApartmentDetails) (entity.Apartment, error)
	UpdateApartment(context.Context, entity.Actor, int64, entity.ApartmentDetails) (entity.Apartment, error)
	Apartments(context.Context, entity.Actor, Page) ([]entity.Apartment, error)
	Apartment(context.Context, entity.Actor, int64) (entity.Apartment, error)
	DeleteApartment(context.Context, entity.Actor, int64) error
	DeleteListing(context.Context, entity.Actor, int64) error
	CreateListing(context.Context, entity.Actor, entity.ListingTerms) (entity.Listing, error)
	UpdateRate(context.Context, entity.Actor, int64, RateInput) (entity.Listing, error)
	PublishListing(context.Context, entity.Actor, int64) (entity.Listing, error)
	ArchiveListing(context.Context, entity.Actor, int64) (entity.Listing, error)
	Listings(context.Context, entity.Actor, Filter) ([]entity.Listing, error)
	Listing(context.Context, entity.Actor, int64) (entity.Listing, error)
}

type CatalogRepository interface {
	Apartments(context.Context, int64, Page) ([]entity.Apartment, error)
	Apartment(ctx context.Context, owner, id int64) (entity.Apartment, error)
	Listings(context.Context, entity.Actor, Filter) ([]entity.Listing, error)
	Listing(context.Context, int64) (entity.Listing, error)
}

type CatalogTx interface {
	InsertApartment(context.Context, int64, entity.ApartmentDetails) (entity.Apartment, error)
	UpdateApartment(ctx context.Context, landlordID, id int64, input entity.ApartmentDetails) (entity.Apartment, error)
	DeleteApartment(ctx context.Context, owner, id int64) error
	DeleteListing(ctx context.Context, id int64) error
	InsertListing(context.Context, int64, entity.ListingTerms) (entity.Listing, error)
	LockListing(context.Context, int64) (entity.Listing, error)
	SetListingStatus(context.Context, int64, string) error
	SetRate(ctx context.Context, id, rate int64) error
	PublishedListing(context.Context, int64) (entity.Listing, error)
	Available(ctx context.Context, apartmentID int64, startDate, endDate string) (bool, error)
}
