package entity_test

import (
	"strings"
	"testing"

	"cian/internal/entity"
)

func TestListingLifecycle(t *testing.T) {
	owner := entity.Actor{ID: 1, Role: entity.RoleLandlord}
	tenant := entity.Actor{ID: 2, Role: entity.RoleTenant}
	l := entity.Listing{ID: 3, LandlordID: owner.ID, Status: entity.ListingDraft,
		ListingTerms: entity.ListingTerms{ApartmentID: 4, RentalType: entity.ShortTerm, RateKopecks: 300000}}
	if !l.VisibleTo(owner) || l.VisibleTo(tenant) || !l.CanTransitionTo(entity.ListingPublished) || l.CanTransitionTo(entity.ListingArchived) {
		t.Fatal("incorrect draft permissions or transition")
	}
	l.Status = entity.ListingPublished
	if !l.VisibleTo(tenant) || !l.CanTransitionTo(entity.ListingArchived) {
		t.Fatal("published listing must be visible and archivable")
	}
	a := l.NewApplication(tenant.ID, entity.ApplicationTerms{StartDate: "2027-01-01", EndDate: "2027-01-05"})
	l.RateKopecks = 400000
	l.Status = entity.ListingArchived
	if l.VisibleTo(tenant) || l.CanTransitionTo(entity.ListingPublished) {
		t.Fatal("archived listing reopened")
	}
	if a.RateKopecks != 300000 || a.ListingID != l.ID || a.TenantID != tenant.ID || !a.CanAccept(a.StartDate) || a.CanAccept(a.EndDate) {
		t.Fatalf("inconsistent application: %+v", a)
	}
	a.Status = entity.ApplicationWithdrawn
	if a.CanAccept(a.StartDate) {
		t.Fatal("withdrawn application is no longer actionable")
	}
}

func TestClosingContract(t *testing.T) {
	c := entity.Contract{ID: 1, Status: entity.ContractConfirmed, StartDate: "2027-02-01", EndDate: "2027-03-01"}
	r := entity.Report{ContractID: c.ID, TotalKopecks: 10000, BalanceKopecks: 10000}
	const before = "2027-01-31"
	if !c.CanCancel(before, r) || c.CanCancel(c.StartDate, r) || c.CanComplete(c.EndDate, r) {
		t.Fatal("unpaid contract boundaries")
	}
	r.PaidKopecks = r.TotalKopecks
	r.BalanceKopecks = 0
	if c.CanCancel(before, r) || c.CanComplete(c.StartDate, r) || !c.CanComplete(c.EndDate, r) {
		t.Fatal("paid contract boundaries")
	}
	r.ContractID++
	if c.CanComplete(c.EndDate, r) {
		t.Fatal("accepted another contract's report")
	}
}

func TestValueLimits(t *testing.T) {
	d := entity.ApartmentDetails{City: " Москва ", Address: " Лесная, 1 ", Rooms: entity.MaxRooms, AreaM2: entity.MaxAreaM2}.Normalized()
	if !d.Valid() || d.City != "Москва" || d.Address != "Лесная, 1" {
		t.Fatal(d)
	}
	d.Rooms++
	if d.Valid() {
		t.Fatal("too many rooms")
	}
	if entity.ValidRate(entity.LongTerm, entity.MinMonthlyRateKopecks-1) || !entity.ValidRate(entity.LongTerm, entity.MinMonthlyRateKopecks) {
		t.Fatal("monthly rate boundary")
	}
	p := entity.PaymentDetails{Method: entity.PaymentCash, AmountKopecks: entity.MaxPaymentKopecks, Reference: strings.Repeat("я", entity.MaxReferenceLength)}
	if !p.Valid() {
		t.Fatal("valid payment rejected")
	}
	p.Reference += "я"
	if p.Valid() {
		t.Fatal("oversized reference accepted")
	}
}
