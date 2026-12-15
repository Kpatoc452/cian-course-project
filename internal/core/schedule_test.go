package core_test

import (
	"errors"
	"testing"

	"cian/internal/core"
	"cian/internal/entity"
)

func TestBuildSchedule(t *testing.T) {
	for _, tc := range []struct {
		name, kind string
		rate       int64
		bounds     []string
		amounts    []int64
	}{
		{"three nights", "SHORT_TERM", 300_000, []string{"2026-12-10", "2026-12-13"}, []int64{900_000}},
		{"partial month", "LONG_TERM", 3_000_000, []string{"2026-12-10", "2027-01-10", "2027-02-10", "2027-02-20"}, []int64{3_000_000, 3_000_000, 1_071_429}},
		{"original anchor after February", "LONG_TERM", 100, []string{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30"}, []int64{100, 100, 100}},
		{"leap year", "LONG_TERM", 100, []string{"2028-01-31", "2028-02-29", "2028-03-31"}, []int64{100, 100}},
		{"half kopeck rounds up", "LONG_TERM", 101, []string{"2027-04-01", "2027-04-16"}, []int64{51}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := core.BuildSchedule(tc.kind, tc.rate, tc.bounds[0], tc.bounds[len(tc.bounds)-1])
			if err != nil || len(got) != len(tc.amounts) {
				t.Fatalf("schedule=%+v err=%v", got, err)
			}
			for i, a := range got {
				if a.StartDate != tc.bounds[i] || a.DueDate != tc.bounds[i] || a.EndDate != tc.bounds[i+1] || a.AmountKopecks != tc.amounts[i] {
					t.Errorf("entry %d = %+v, want [%s, %s), due on first day, %d kopecks", i, a, tc.bounds[i], tc.bounds[i+1], tc.amounts[i])
				}
			}
		})
	}
}

func TestBuildScheduleRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		kind       string
		rate       int64
		start, end string
	}{
		{"WEEKLY", 100, "2027-01-01", "2027-01-02"},
		{"SHORT_TERM", 0, "2027-01-01", "2027-01-02"},
		{"LONG_TERM", -100, "2027-01-01", "2027-01-02"},
		{"LONG_TERM", 100, "2027-02-29", "2027-03-01"},
		{"SHORT_TERM", 100, "2027-01-01", "2027-01-01"},
		{"LONG_TERM", 100, "2027-01-02", "2027-01-01"},
		{"SHORT_TERM", 100, "2027-01-01", "2037-01-02"},
		{"SHORT_TERM", 1 << 62, "2027-01-01", "2027-01-05"},
	} {
		if _, err := core.BuildSchedule(tc.kind, tc.rate, tc.start, tc.end); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%+v: got %v, want invalid input", tc, err)
		}
	}
}

func TestSummarize(t *testing.T) {
	entries := []entity.Accrual{
		{Status: "OPEN", DueDate: "2026-12-10", AmountKopecks: 3_000_000, PaidKopecks: 3_000_000},
		{Status: "OPEN", DueDate: "2027-01-10", AmountKopecks: 3_000_000, PaidKopecks: 1_000_000},
		{Status: "OPEN", DueDate: "2027-02-10", AmountKopecks: 1_071_429},
		{Status: "VOID", DueDate: "2026-01-10", AmountKopecks: 99_000},
	}
	for date, overdue := range map[string]int64{"2027-01-10": 0, "2027-01-11": 2_000_000, "2027-02-11": 3_071_429} {
		want := entity.Report{ContractID: 42, TotalKopecks: 7_071_429, PaidKopecks: 4_000_000, BalanceKopecks: 3_071_429, OverdueKopecks: overdue, VoidedKopecks: 99_000}
		if got := core.Summarize(42, entries, date); got != want {
			t.Errorf("%s: got %+v, want %+v", date, got, want)
		}
	}
}
