package entity

import (
	"time"
)

const (
	AccrualOpen         = "OPEN"
	AccrualVoid         = "VOID"
	MaxPaymentKopecks   = 4_000_000_000_000_000
	MaxReferenceLength  = 128
	PaymentCash         = "CASH"
	PaymentBankTransfer = "BANK_TRANSFER"
)

type Accrual struct {
	ID            int64  `json:"id"`
	ContractID    int64  `json:"contract_id"`
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	DueDate       string `json:"due_date"`
	AmountKopecks int64  `json:"amount_kopecks"`
	PaidKopecks   int64  `json:"paid_kopecks"`
	Status        string `json:"status"`
}

type PaymentDetails struct {
	AmountKopecks int64  `json:"amount_kopecks"`
	Method        string `json:"method"`
	Reference     string `json:"reference"`
}

type Payment struct {
	ID         int64 `json:"id"`
	ContractID int64 `json:"contract_id"`
	PaymentDetails
	CreatedAt time.Time `json:"created_at"`
}

func (p PaymentDetails) Valid() bool {
	return ValidText(p.Reference, 1, MaxReferenceLength) && p.AmountKopecks > 0 && p.AmountKopecks <= MaxPaymentKopecks &&
		(p.Method == PaymentBankTransfer || p.Method == PaymentCash)
}

func (p Payment) Matches(contractID int64, details PaymentDetails) bool {
	return p.ContractID == contractID && p.PaymentDetails == details
}
