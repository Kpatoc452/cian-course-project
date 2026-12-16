package core

import (
	"context"

	"cian/internal/entity"
)

type RentalAPI interface {
	Apply(context.Context, entity.Actor, entity.ApplicationTerms) (entity.Application, error)
	Applications(context.Context, entity.Actor, Page) ([]entity.Application, error)
	Withdraw(context.Context, entity.Actor, int64) (entity.Application, error)
	Reject(context.Context, entity.Actor, int64) (entity.Application, error)
	Accept(context.Context, entity.Actor, int64) (entity.Contract, bool, error)
	Contracts(context.Context, entity.Actor, Page) ([]entity.Contract, error)
	Contract(context.Context, entity.Actor, int64) (entity.Contract, error)
	Cancel(context.Context, entity.Actor, int64) (entity.Contract, error)
	Complete(context.Context, entity.Actor, int64) (entity.Contract, error)
}

type RentalRepository interface {
	Applications(context.Context, entity.Actor, Page) ([]entity.Application, error)
	Contracts(context.Context, entity.Actor, Page) ([]entity.Contract, error)
	Contract(context.Context, int64) (entity.Contract, error)
}

type RentalTx interface {
	InsertApplication(context.Context, entity.Application) (int64, error)
	LockApplication(context.Context, int64) (entity.Application, error)
	SetApplicationStatus(context.Context, int64, string) error
	ContractForApplication(context.Context, int64) (entity.Contract, error)
	InsertContract(context.Context, entity.Application) (entity.Contract, error)
	LockContract(context.Context, int64) (entity.Contract, error)
	SetContractStatus(context.Context, int64, string) error
}
