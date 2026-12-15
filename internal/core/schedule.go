package core

import (
	"fmt"
	"time"

	"cian/internal/entity"
)

const (
	maxRentalYears = 10
	monthsPerYear  = 12
	calendarDay    = 24 * time.Hour
)

func period(startDate, endDate string) (time.Time, time.Time, error) {
	start, err1 := time.Parse(time.DateOnly, startDate)
	end, err2 := time.Parse(time.DateOnly, endDate)
	if err1 != nil || err2 != nil || start.Year() < 1 || !end.After(start) {
		return start, end, fmt.Errorf("%w: expected start_date < end_date in YYYY-MM-DD format", ErrInvalid)
	}
	return start, end, nil
}

func rentalPeriod(startDate, endDate string) (time.Time, time.Time, error) {
	start, end, err := period(startDate, endDate)
	if err == nil && end.After(monthBoundary(start, maxRentalYears*monthsPerYear)) {
		err = fmt.Errorf("%w: maximum rental period is %d years", ErrInvalid, maxRentalYears)
	}
	return start, end, err
}

// BuildSchedule uses civil dates in UTC to avoid daylight-saving shifts.
// Rate and duration bounds guarantee that all products fit in int64.
func BuildSchedule(kind string, rate int64, startDate, endDate string) ([]entity.Accrual, error) {
	if !entity.ValidRate(kind, rate) {
		return nil, fmt.Errorf("%w: rental_type or rate_kopecks", ErrInvalid)
	}
	start, end, err := rentalPeriod(startDate, endDate)
	if err != nil {
		return nil, err
	}
	var schedule []entity.Accrual
	for current, month := start, 1; current.Before(end); month++ {
		next := end
		amount := rate * days(current, end)
		if kind == entity.LongTerm {
			boundary := monthBoundary(start, month)
			if boundary.Before(end) {
				next = boundary
			}
			full := days(current, boundary)
			amount = (rate*days(current, next) + full/2) / full
		}
		due := current.Format(time.DateOnly)
		schedule = append(schedule, entity.Accrual{StartDate: due, EndDate: next.Format(time.DateOnly), DueDate: due, AmountKopecks: amount, Status: entity.AccrualOpen})
		current = next
	}
	return schedule, nil
}

// Anchor to the original day so that January 31 -> February 28 -> March 31.
func monthBoundary(start time.Time, months int) time.Time {
	last := time.Date(start.Year(), start.Month()+time.Month(months)+1, 0, 0, 0, 0, 0, time.UTC)
	return last.AddDate(0, 0, min(start.Day()-last.Day(), 0))
}

func days(start, end time.Time) int64 { return int64(end.Sub(start) / calendarDay) }

// Summarize assumes FIFO allocation and accepts a Moscow calendar date.
func Summarize(contractID int64, schedule []entity.Accrual, today string) entity.Report {
	result := entity.Report{ContractID: contractID}
	for _, a := range schedule {
		if a.Status == entity.AccrualVoid {
			result.VoidedKopecks += a.AmountKopecks
			continue
		}
		result.TotalKopecks += a.AmountKopecks
		result.PaidKopecks += a.PaidKopecks
		if a.DueDate < today {
			result.OverdueKopecks += a.AmountKopecks - a.PaidKopecks
		}
	}
	result.BalanceKopecks = result.TotalKopecks - result.PaidKopecks
	return result
}
