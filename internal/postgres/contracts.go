package postgres

import (
	"context"

	"cian/internal/core"
	"cian/internal/entity"
)

const partyScope = `(($1='LANDLORD' AND p.landlord_id=$2) OR ($1='TENANT' AND a.tenant_id=$2))`

const contractQuery = `SELECT c.id,c.application_id,c.apartment_id,a.tenant_id,p.landlord_id,
 c.start_date::text,c.end_date::text,l.rental_type,a.rate_kopecks,c.status
 FROM contracts c JOIN applications a ON a.id=c.application_id
 JOIN listings l ON l.id=a.listing_id JOIN apartments p ON p.id=c.apartment_id `

func (s *Store) Contracts(ctx context.Context, actor entity.Actor, page core.Page) ([]entity.Contract, error) {
	return many[entity.Contract](ctx, s.pool, contractQuery+"WHERE "+partyScope+" ORDER BY c.id DESC LIMIT $3 OFFSET $4", actor.Role, actor.ID, page.Limit, page.Offset)
}

func (s *Store) Contract(ctx context.Context, id int64) (entity.Contract, error) {
	return one[entity.Contract](ctx, s.pool, contractQuery+"WHERE c.id=$1", id)
}

func (tx transaction) LockContract(ctx context.Context, id int64) (entity.Contract, error) {
	return one[entity.Contract](ctx, tx, contractQuery+"WHERE c.id=$1 FOR UPDATE OF c", id)
}

func (tx transaction) ContractForApplication(ctx context.Context, id int64) (entity.Contract, error) {
	return one[entity.Contract](ctx, tx, contractQuery+"WHERE c.application_id=$1", id)
}

func (tx transaction) InsertContract(ctx context.Context, a entity.Application) (entity.Contract, error) {
	_, err := tx.Exec(ctx, `INSERT INTO contracts(application_id,apartment_id,start_date,end_date)
 VALUES ($1,$2,$3::text::date,$4::text::date)`, a.ID, a.ApartmentID, a.StartDate, a.EndDate)
	if err != nil {
		return entity.Contract{}, err
	}
	return tx.ContractForApplication(ctx, a.ID)
}

func (tx transaction) SetContractStatus(ctx context.Context, id int64, status string) error {
	_, err := tx.Exec(ctx, "UPDATE contracts SET status=$2 WHERE id=$1", id, status)
	return err
}
