package core

import (
	"context"
	"strings"

	"cian/internal/entity"
)

func (s *Service) CreateApartment(ctx context.Context, actor entity.Actor, input entity.ApartmentDetails) (entity.Apartment, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Apartment{}, ErrForbidden
	}
	input = input.Normalized()
	if !input.Valid() {
		return entity.Apartment{}, ErrInvalid
	}
	var apt entity.Apartment
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		apt, err = tx.InsertApartment(ctx, actor.ID, input)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, actor.ID, "APARTMENT_CREATED", "apartment", apt.ID)
	})
	return committed(apt, err)
}

func (s *Service) UpdateApartment(ctx context.Context, actor entity.Actor, id int64, input entity.ApartmentDetails) (entity.Apartment, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Apartment{}, ErrForbidden
	}
	input = input.Normalized()
	if !input.Valid() {
		return entity.Apartment{}, ErrInvalid
	}
	var apt entity.Apartment
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		apt, err = tx.UpdateApartment(ctx, actor.ID, id, input)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, actor.ID, "APARTMENT_UPDATED", "apartment", id)
	})
	return committed(apt, err)
}

func (s *Service) Apartments(ctx context.Context, actor entity.Actor, page Page) ([]entity.Apartment, error) {
	if actor.Role != entity.RoleLandlord {
		return nil, ErrForbidden
	}
	if !page.valid() {
		return nil, ErrInvalid
	}
	return s.store.Apartments(ctx, actor.ID, page)
}

func (s *Service) CreateListing(ctx context.Context, actor entity.Actor, input entity.ListingTerms) (entity.Listing, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Listing{}, ErrForbidden
	}
	if input.ApartmentID <= 0 || !entity.ValidRate(input.RentalType, input.RateKopecks) {
		return entity.Listing{}, ErrInvalid
	}
	var listing entity.Listing
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		listing, err = tx.InsertListing(ctx, actor.ID, input)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, actor.ID, "LISTING_CREATED", "listing", listing.ID)
	})
	return committed(listing, err)
}

func (s *Service) UpdateRate(ctx context.Context, actor entity.Actor, id int64, input RateInput) (entity.Listing, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Listing{}, ErrForbidden
	}
	var listing entity.Listing
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		listing, err = tx.LockListing(ctx, id)
		if err != nil {
			return err
		}
		if listing.LandlordID != actor.ID {
			return ErrNotFound
		}
		if listing.Status == entity.ListingArchived {
			return ErrConflict
		}
		if !entity.ValidRate(listing.RentalType, input.RateKopecks) {
			return ErrInvalid
		}
		if listing.RateKopecks == input.RateKopecks {
			return nil
		}
		if err = tx.SetRate(ctx, id, input.RateKopecks); err != nil {
			return err
		}
		listing.RateKopecks = input.RateKopecks
		return tx.Audit(ctx, actor.ID, "LISTING_RATE_CHANGED", "listing", id)
	})
	return committed(listing, err)
}

func (s *Service) PublishListing(ctx context.Context, actor entity.Actor, id int64) (entity.Listing, error) {
	return s.moveListing(ctx, actor, id, entity.ListingPublished)
}

func (s *Service) ArchiveListing(ctx context.Context, actor entity.Actor, id int64) (entity.Listing, error) {
	return s.moveListing(ctx, actor, id, entity.ListingArchived)
}

func (s *Service) moveListing(ctx context.Context, actor entity.Actor, id int64, to string) (entity.Listing, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Listing{}, ErrForbidden
	}
	var listing entity.Listing
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		listing, err = tx.LockListing(ctx, id)
		if err != nil {
			return err
		}
		if listing.LandlordID != actor.ID {
			return ErrNotFound
		}
		if !listing.CanTransitionTo(to) {
			return ErrConflict
		}
		if err := tx.SetListingStatus(ctx, id, to); err != nil {
			return err
		}
		listing.Status = to
		return tx.Audit(ctx, actor.ID, "LISTING_"+to, "listing", id)
	})
	return committed(listing, err)
}

const (
	SortNewest   = "newest"
	SortOldest   = "oldest"
	SortRateAsc  = "rate_asc"
	SortRateDesc = "rate_desc"
)

func (s *Service) Listings(ctx context.Context, actor entity.Actor, f Filter) ([]entity.Listing, error) {
	if !actor.IsParticipant() {
		return nil, ErrForbidden
	}
	f.City = strings.TrimSpace(f.City)
	switch f.Sort {
	case "", SortNewest, SortOldest, SortRateAsc, SortRateDesc:
	default:
		return nil, ErrInvalid
	}
	if !f.valid() || !entity.ValidText(f.City, 0, entity.MaxCityLength) || f.Rooms < 0 || f.Rooms > entity.MaxRooms ||
		f.MinRate < 0 || f.MaxRate < 0 || (f.MaxRate != 0 && f.MinRate > f.MaxRate) ||
		(f.RentalType != "" && f.RentalType != entity.ShortTerm && f.RentalType != entity.LongTerm) {
		return nil, ErrInvalid
	}
	if f.StartDate != "" || f.EndDate != "" {
		if _, _, err := rentalPeriod(f.StartDate, f.EndDate); err != nil {
			return nil, err
		}
	}
	return s.store.Listings(ctx, actor, f)
}

func (s *Service) Listing(ctx context.Context, actor entity.Actor, id int64) (entity.Listing, error) {
	if !actor.IsParticipant() {
		return entity.Listing{}, ErrForbidden
	}
	l, err := s.store.Listing(ctx, id)
	if err != nil {
		return entity.Listing{}, err
	}
	if !l.VisibleTo(actor) {
		return entity.Listing{}, ErrNotFound
	}
	return l, nil
}

func (s *Service) Apartment(ctx context.Context, actor entity.Actor, id int64) (entity.Apartment, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Apartment{}, ErrForbidden
	}
	return s.store.Apartment(ctx, actor.ID, id)
}

func (s *Service) DeleteApartment(ctx context.Context, actor entity.Actor, id int64) error {
	if actor.Role != entity.RoleLandlord {
		return ErrForbidden
	}
	return s.store.WithinTx(ctx, func(tx Tx) error {
		if err := tx.DeleteApartment(ctx, actor.ID, id); err != nil {
			return err
		}
		return tx.Audit(ctx, actor.ID, "APARTMENT_DELETED", "apartment", id)
	})
}

func (s *Service) DeleteListing(ctx context.Context, actor entity.Actor, id int64) error {
	if actor.Role != entity.RoleLandlord {
		return ErrForbidden
	}
	return s.store.WithinTx(ctx, func(tx Tx) error {
		l, err := tx.LockListing(ctx, id)
		if err != nil {
			return err
		}
		if l.LandlordID != actor.ID {
			return ErrNotFound
		}
		if l.Status != entity.ListingDraft {
			return ErrConflict
		}
		if err = tx.DeleteListing(ctx, id); err != nil {
			return err
		}
		return tx.Audit(ctx, actor.ID, "LISTING_DELETED", "listing", id)
	})
}
