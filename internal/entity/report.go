package entity

type Report struct {
	ContractID     int64 `json:"contract_id"`
	TotalKopecks   int64 `json:"total_kopecks"`
	PaidKopecks    int64 `json:"paid_kopecks"`
	BalanceKopecks int64 `json:"balance_kopecks"`
	OverdueKopecks int64 `json:"overdue_kopecks"`
	VoidedKopecks  int64 `json:"voided_kopecks"`
}
