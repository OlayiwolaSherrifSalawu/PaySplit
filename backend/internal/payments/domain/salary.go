// Package domain holds the payments context's business rules. In M2 that's
// only the expected salary date; M3 adds accounts and the ledger.
package domain

import (
	"errors"
	"time"
	_ "time/tzdata" // the distroless image has no zone files; embed them
)

// Lagos is PaySplit's business time zone: "the 31st" means the 31st in Nigeria.
var Lagos = mustLoad("Africa/Lagos")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

var ErrInvalidSalaryDay = errors.New("Choose a day from 1 to 31")

func ValidateSalaryDay(day int) error {
	if day < 1 || day > 31 {
		return ErrInvalidSalaryDay
	}
	return nil
}

// NextExpectedDate is the next date on or after today (in Lagos) that falls
// on the given day of the month. Months without that day use their last day
// (31 → 30 April, 28 or 29 February). It's an estimate for display only:
// nothing is ever triggered by this date.
func NextExpectedDate(day int, today time.Time) time.Time {
	t := today.In(Lagos)
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Lagos)
	for m := 0; ; m++ {
		first := time.Date(t.Year(), t.Month()+time.Month(m), 1, 0, 0, 0, 0, Lagos)
		d := time.Date(first.Year(), first.Month(), min(day, daysIn(first)), 0, 0, 0, 0, Lagos)
		if !d.Before(start) {
			return d
		}
	}
}

// CycleDate is this month's expected date (in Lagos) for the salary day:
// the date the current cycle's salary is due.
func CycleDate(day int, today time.Time) time.Time {
	t := today.In(Lagos)
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, Lagos)
	return time.Date(t.Year(), t.Month(), min(day, daysIn(first)), 0, 0, 0, 0, Lagos)
}

// Awaiting reports whether this cycle's salary is overdue: its date has
// passed (the day after it has begun, in Lagos) and nothing has been paid
// since that date. On the date itself the salary may still arrive.
func Awaiting(day int, today time.Time, lastPaid *time.Time) bool {
	due := CycleDate(day, today)
	if today.In(Lagos).Before(due.AddDate(0, 0, 1)) {
		return false
	}
	return lastPaid == nil || lastPaid.Before(due)
}

func daysIn(firstOfMonth time.Time) int {
	return firstOfMonth.AddDate(0, 1, -1).Day()
}
