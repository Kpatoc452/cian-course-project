package postgres

import (
	"context"

	"cian/internal/core"
	"cian/internal/entity"
)

const apartmentFields = "id, landlord_id, city, address, rooms, area_m2, description"

func (s *Store) Apartments(ctx context.Context, owner int64, p core.Page) ([]entity.Apartment, error) {
	return many[entity.Apartment](ctx, s.pool, `SELECT `+apartmentFields+` FROM apartments
 WHERE landlord_id=$1 ORDER BY id DESC LIMIT $2 OFFSET $3`, owner, p.Limit, p.Offset)
}

func (tx transaction) InsertApartment(ctx context.Context, owner int64, a entity.ApartmentDetails) (entity.Apartment, error) {
	return one[entity.Apartment](ctx, tx, `INSERT INTO apartments(landlord_id,city,address,rooms,area_m2,description)
 VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+apartmentFields, owner, a.City, a.Address, a.Rooms, a.AreaM2, a.Description)
}

func (tx transaction) UpdateApartment(ctx context.Context, owner, id int64, a entity.ApartmentDetails) (entity.Apartment, error) {
	return one[entity.Apartment](ctx, tx, `UPDATE apartments SET city=$3,address=$4,rooms=$5,area_m2=$6,description=$7
 WHERE landlord_id=$1 AND id=$2 RETURNING `+apartmentFields, owner, id, a.City, a.Address, a.Rooms, a.AreaM2, a.Description)
}

const listingQuery = `SELECT l.id, l.apartment_id, l.rental_type, l.rate_kopecks, l.status,
 p.landlord_id, p.city, p.address, p.rooms, p.area_m2, p.description
 FROM listings l JOIN apartments p ON p.id=l.apartment_id `

func (s *Store) Listing(ctx context.Context, id int64) (entity.Listing, error) {
	return one[entity.Listing](ctx, s.pool, listingQuery+"WHERE l.id=$1", id)
}

func (s *Store) Apartment(ctx context.Context, owner, id int64) (entity.Apartment, error) {
	return one[entity.Apartment](ctx, s.pool, "SELECT "+apartmentFields+" FROM apartments WHERE landlord_id=$1 AND id=$2", owner, id)
}

func (tx transaction) DeleteApartment(ctx context.Context, owner, id int64) error {
	// Lock the parent first so a new listing cannot obtain an FK key-share lock.
	if err := tx.QueryRow(ctx, "SELECT id FROM apartments WHERE landlord_id=$1 AND id=$2 FOR UPDATE", owner, id).Scan(&id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM apartments WHERE id=$1 AND NOT EXISTS
	(SELECT FROM listings WHERE apartment_id=$1)`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return core.ErrConflict
	}
	return err
}

func (tx transaction) DeleteListing(ctx context.Context, id int64) error {
	_, err := tx.Exec(ctx, "DELETE FROM listings WHERE id=$1", id)
	return err
}

func (s *Store) Listings(ctx context.Context, actor entity.Actor, f core.Filter) ([]entity.Listing, error) {
	order := "l.id DESC"
	switch f.Sort {
	case core.SortOldest:
		order = "l.id ASC"
	case core.SortRateAsc:
		order = "l.rate_kopecks ASC, l.id DESC"
	case core.SortRateDesc:
		order = "l.rate_kopecks DESC, l.id DESC"
	}
	return many[entity.Listing](ctx, s.pool, listingQuery+`
 WHERE (($1='LANDLORD' AND p.landlord_id=$2) OR ($1='TENANT' AND l.status='PUBLISHED'))
   AND ($3='' OR lower(p.city)=lower($3))
   AND ($4::integer=0 OR p.rooms=$4)
   AND ($5='' OR l.rental_type=$5)
   AND l.rate_kopecks>=$6 AND ($7::bigint=0 OR l.rate_kopecks<=$7)
   AND ($8='' OR NOT EXISTS (
     SELECT 1 FROM contracts c WHERE c.apartment_id=p.id AND c.status<>'CANCELLED'
      AND daterange(c.start_date,c.end_date,'[)') &&
          daterange(NULLIF($8,'')::date,NULLIF($9,'')::date,'[)')
   ))
 ORDER BY `+order+` LIMIT $10 OFFSET $11`, actor.Role, actor.ID, f.City, f.Rooms, f.RentalType, f.MinRate, f.MaxRate, f.StartDate, f.EndDate, f.Limit, f.Offset)
}

func (tx transaction) InsertListing(ctx context.Context, owner int64, l entity.ListingTerms) (entity.Listing, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO listings(apartment_id,rental_type,rate_kopecks)
 SELECT id,$3,$4 FROM apartments WHERE id=$1 AND landlord_id=$2 RETURNING id`,
		l.ApartmentID, owner, l.RentalType, l.RateKopecks).Scan(&id)
	if err != nil {
		return entity.Listing{}, err
	}
	return one[entity.Listing](ctx, tx, listingQuery+"WHERE l.id=$1", id)
}

func (tx transaction) LockListing(ctx context.Context, id int64) (entity.Listing, error) {
	return one[entity.Listing](ctx, tx, listingQuery+"WHERE l.id=$1 FOR UPDATE OF l", id)
}

func (tx transaction) PublishedListing(ctx context.Context, id int64) (entity.Listing, error) {
	return one[entity.Listing](ctx, tx, listingQuery+"WHERE l.id=$1 AND l.status='PUBLISHED' FOR SHARE OF l", id)
}

func (tx transaction) SetRate(ctx context.Context, id, rate int64) error {
	_, err := tx.Exec(ctx, "UPDATE listings SET rate_kopecks=$2 WHERE id=$1", id, rate)
	return err
}

func (tx transaction) SetListingStatus(ctx context.Context, id int64, status string) error {
	_, err := tx.Exec(ctx, "UPDATE listings SET status=$2 WHERE id=$1", id, status)
	return err
}

func (tx transaction) Available(ctx context.Context, id int64, start, end string) (bool, error) {
	var free bool
	err := tx.QueryRow(ctx, `SELECT NOT EXISTS (
 SELECT 1 FROM contracts WHERE apartment_id=$1 AND status<>'CANCELLED'
 AND daterange(start_date,end_date,'[)') && daterange($2::text::date,$3::text::date,'[)'))`, id, start, end).Scan(&free)
	return free, err
}
