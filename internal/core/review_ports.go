package core

import (
	"context"

	"cian/internal/entity"
)

type ReviewAPI interface {
	CreateReview(context.Context, entity.Actor, entity.ReviewInput) (entity.Review, error)
	Review(context.Context, entity.Actor, int64) (entity.Review, error)
	Reviews(context.Context, entity.Actor, Page) ([]entity.Review, error)
	UpdateReview(context.Context, entity.Actor, int64, entity.ReviewDetails) (entity.Review, error)
	DeleteReview(context.Context, entity.Actor, int64) error
}

type ReviewRepository interface {
	Reviews(context.Context, entity.Actor, Page) ([]entity.Review, error)
	Review(context.Context, entity.Actor, int64) (entity.Review, error)
}

type ReviewTx interface {
	InsertReview(context.Context, entity.ReviewInput) (entity.Review, error)
	UpdateReview(context.Context, int64, entity.ReviewDetails) (entity.Review, error)
	DeleteReview(context.Context, int64) error
}
