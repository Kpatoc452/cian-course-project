package postgres

import (
	"context"

	"cian/internal/core"
	"cian/internal/entity"
)

const applicationQuery = `SELECT a.id,a.listing_id,a.start_date::text,a.end_date::text,
 l.apartment_id,a.tenant_id,p.landlord_id,l.rental_type,a.rate_kopecks,a.status
 FROM applications a JOIN listings l ON l.id=a.listing_id
 JOIN apartments p ON p.id=l.apartment_id `

func (s *Store) Applications(ctx context.Context, actor entity.Actor, page core.Page) ([]entity.Application, error) {
	return many[entity.Application](ctx, s.pool, applicationQuery+"WHERE "+partyScope+" ORDER BY a.id DESC LIMIT $3 OFFSET $4", actor.Role, actor.ID, page.Limit, page.Offset)
}

func (tx transaction) InsertApplication(ctx context.Context, a entity.Application) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO applications(listing_id,tenant_id,start_date,end_date,rate_kopecks)
 VALUES ($1,$2,$3::text::date,$4::text::date,$5) RETURNING id`, a.ListingID, a.TenantID, a.StartDate, a.EndDate, a.RateKopecks).Scan(&id)
	return id, err
}

func (tx transaction) LockApplication(ctx context.Context, id int64) (entity.Application, error) {
	// Serialize decisions across listings for the same apartment. NO KEY UPDATE
	// still permits foreign-key checks for unrelated records.
	return one[entity.Application](ctx, tx, applicationQuery+"WHERE a.id=$1 FOR NO KEY UPDATE OF p, a", id)
}

func (tx transaction) SetApplicationStatus(ctx context.Context, id int64, status string) error {
	_, err := tx.Exec(ctx, "UPDATE applications SET status=$2 WHERE id=$1", id, status)
	return err
}
