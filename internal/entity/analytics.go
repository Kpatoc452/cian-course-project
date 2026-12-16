package entity

// AnalyticsRow limits the visible fields of each read model to its public
// contract. Every result page contains rows of exactly one of these types.
type AnalyticsRow interface {
	analyticsRow()
}

type Occupancy struct {
	ApartmentID  int64   `json:"apartment_id"`
	OccupiedDays int64   `json:"occupied_days"`
	FreeDays     int64   `json:"free_days"`
	OccupancyPct float64 `json:"occupancy_pct"`
}

type Funnel struct {
	ListingID     int64   `json:"listing_id"`
	Submitted     int64   `json:"submitted"`
	Accepted      int64   `json:"accepted"`
	Rejected      int64   `json:"rejected"`
	Withdrawn     int64   `json:"withdrawn"`
	ConversionPct float64 `json:"conversion_pct"`
}

type Revenue struct {
	Month        string `json:"month"`
	Method       string `json:"method"`
	PaymentCount int64  `json:"payment_count"`
	PaidKopecks  int64  `json:"paid_kopecks"`
}

type Cancellations struct {
	RentalType      string  `json:"rental_type"`
	Contracts       int64   `json:"contracts"`
	Cancelled       int64   `json:"cancelled"`
	CancellationPct float64 `json:"cancellation_pct"`
}

type Demand struct {
	City          string `json:"city"`
	RentalType    string `json:"rental_type"`
	Applications  int64  `json:"applications"`
	UniqueTenants int64  `json:"unique_tenants"`
}

type Durations struct {
	RentalType string  `json:"rental_type"`
	Completed  int64   `json:"completed"`
	AvgDays    float64 `json:"avg_days"`
	MinDays    int64   `json:"min_days"`
	MaxDays    int64   `json:"max_days"`
}

type Arrears struct {
	ContractID       int64  `json:"contract_id"`
	ApartmentID      int64  `json:"apartment_id"`
	AccruedKopecks   int64  `json:"accrued_kopecks"`
	PaidKopecks      int64  `json:"paid_kopecks"`
	BalanceKopecks   int64  `json:"balance_kopecks"`
	OverdueKopecks   int64  `json:"overdue_kopecks"`
	FirstOverdueDate string `json:"first_overdue_date"`
}

type Performance struct {
	Position       int64   `json:"position"`
	ApartmentID    int64   `json:"apartment_id"`
	OccupiedDays   int64   `json:"occupied_days"`
	OccupancyPct   float64 `json:"occupancy_pct"`
	AccruedKopecks int64   `json:"accrued_kopecks"`
	PaidKopecks    int64   `json:"paid_kopecks"`
	BalanceKopecks int64   `json:"balance_kopecks"`
}

func (Occupancy) analyticsRow()     {}
func (Funnel) analyticsRow()        {}
func (Revenue) analyticsRow()       {}
func (Cancellations) analyticsRow() {}
func (Demand) analyticsRow()        {}
func (Durations) analyticsRow()     {}
func (Arrears) analyticsRow()       {}
func (Performance) analyticsRow()   {}
