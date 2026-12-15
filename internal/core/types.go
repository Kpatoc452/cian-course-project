package core

type Page struct{ Limit, Offset int }

type API interface {
	CatalogAPI
	RentalAPI
	ReviewAPI
	FinanceAPI
	ReportingAPI
}
