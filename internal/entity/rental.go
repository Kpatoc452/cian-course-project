package entity

const (
	ApplicationSubmitted = "SUBMITTED"
	ApplicationAccepted  = "ACCEPTED"
	ApplicationRejected  = "REJECTED"
	ApplicationWithdrawn = "WITHDRAWN"
	ContractConfirmed    = "CONFIRMED"
	ContractCancelled    = "CANCELLED"
	ContractCompleted    = "COMPLETED"
)

type ApplicationTerms struct {
	ListingID int64  `json:"listing_id"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type Application struct {
	ID int64 `json:"id"`
	ApplicationTerms
	ApartmentID int64  `json:"apartment_id"`
	TenantID    int64  `json:"tenant_id"`
	LandlordID  int64  `json:"landlord_id"`
	RentalType  string `json:"rental_type"`
	RateKopecks int64  `json:"rate_kopecks"`
	Status      string `json:"status"`
}

type Contract struct {
	ID            int64  `json:"id"`
	ApplicationID int64  `json:"application_id"`
	ApartmentID   int64  `json:"apartment_id"`
	TenantID      int64  `json:"tenant_id"`
	LandlordID    int64  `json:"landlord_id"`
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	RentalType    string `json:"rental_type"`
	RateKopecks   int64  `json:"rate_kopecks"`
	Status        string `json:"status"`
}

// NewApplication snapshots the current rate so later listing changes do not affect it.
func (l Listing) NewApplication(tenantID int64, terms ApplicationTerms) Application {
	terms.ListingID = l.ID
	return Application{
		ApplicationTerms: terms,
		TenantID:         tenantID,
		LandlordID:       l.LandlordID,
		ApartmentID:      l.ApartmentID,
		RentalType:       l.RentalType,
		RateKopecks:      l.RateKopecks,
		Status:           ApplicationSubmitted,
	}
}

// Calendar dates use YYYY-MM-DD in the business time zone.
func (a Application) CanAccept(today string) bool {
	return a.Status == ApplicationSubmitted && a.StartDate >= today
}

func (c Contract) CanCancel(today string, report Report) bool {
	return c.Status == ContractConfirmed && report.ContractID == c.ID && today < c.StartDate && report.PaidKopecks == 0
}

func (c Contract) CanComplete(today string, report Report) bool {
	return c.Status == ContractConfirmed && report.ContractID == c.ID && today >= c.EndDate && report.BalanceKopecks == 0
}
