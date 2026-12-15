package core

import (
	"context"
	"time"
	_ "time/tzdata"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

type Store interface {
	WithinTx(context.Context, func(Tx) error) error
	CatalogRepository
	RentalRepository
	ReviewRepository
	FinanceRepository
	ReportingRepository
}

// Tx methods operate on a single snapshot per statement. Lock methods retain
// their row locks until the enclosing WithinTx commits or rolls back.
type Tx interface {
	Audit(ctx context.Context, actorID int64, action, entityType string, entityID int64) error
	CatalogTx
	RentalTx
	ReviewTx
	FinanceTx
}

type Service struct {
	store    Store
	now      func() time.Time
	location *time.Location
}

var _ API = (*Service)(nil)

func New(store Store) *Service { return NewWithClock(store, time.Now) }

func NewWithClock(store Store, now func() time.Time) *Service {
	// Embed tzdata so the calendar is also available on minimal container images.
	zone, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		panic(err)
	}
	return &Service{store: store, now: now, location: zone}
}

// Do not return records loaded inside a transaction if authorization failed
// or the transaction rolled back.
func committed[T any](value T, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	return value, nil
}

func (s *Service) today() string { return s.now().In(s.location).Format(time.DateOnly) }

func (p *Page) valid() bool {
	if p.Limit == 0 {
		p.Limit = DefaultPageSize
	}
	return p.Limit >= 1 && p.Limit <= MaxPageSize && p.Offset >= 0
}
