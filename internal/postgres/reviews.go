package postgres

import (
	"context"

	"cian/internal/core"
	"cian/internal/entity"
)

const reviewFields = "contract_id,rating,comment,created_at"
const reviewQuery = `SELECT r.contract_id,r.rating,r.comment,r.created_at
 FROM reviews r JOIN contracts c ON c.id=r.contract_id JOIN applications a ON a.id=c.application_id
 JOIN apartments p ON p.id=c.apartment_id WHERE ` + partyScope

func (s *Store) Reviews(ctx context.Context, a entity.Actor, p core.Page) ([]entity.Review, error) {
	return many[entity.Review](ctx, s.pool, reviewQuery+" ORDER BY r.contract_id DESC LIMIT $3 OFFSET $4", a.Role, a.ID, p.Limit, p.Offset)
}

func (s *Store) Review(ctx context.Context, a entity.Actor, id int64) (entity.Review, error) {
	return one[entity.Review](ctx, s.pool, reviewQuery+" AND r.contract_id=$3", a.Role, a.ID, id)
}

func (tx transaction) InsertReview(ctx context.Context, input entity.ReviewInput) (entity.Review, error) {
	return one[entity.Review](ctx, tx, "INSERT INTO reviews(contract_id,rating,comment) VALUES($1,$2,$3) RETURNING "+reviewFields, input.ContractID, input.Rating, input.Comment)
}

func (tx transaction) UpdateReview(ctx context.Context, id int64, input entity.ReviewDetails) (entity.Review, error) {
	return one[entity.Review](ctx, tx, "UPDATE reviews SET rating=$2,comment=$3 WHERE contract_id=$1 RETURNING "+reviewFields, id, input.Rating, input.Comment)
}

func (tx transaction) DeleteReview(ctx context.Context, id int64) error {
	tag, err := tx.Exec(ctx, "DELETE FROM reviews WHERE contract_id=$1", id)
	if err == nil && tag.RowsAffected() == 0 {
		return core.ErrNotFound
	}
	return err
}
