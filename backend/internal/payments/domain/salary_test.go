package domain

import (
	"errors"
	"testing"
	"time"
)

func lagos(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 14, 30, 0, 0, Lagos) }

func TestNextExpectedDate(t *testing.T) {
	for _, tc := range []struct {
		day   int
		today time.Time
		want  string
	}{
		{31, lagos(2026, 4, 10), "2026-04-30"},
		{31, lagos(2027, 2, 1), "2027-02-28"},
		{29, lagos(2028, 2, 1), "2028-02-29"},
		{30, lagos(2028, 2, 1), "2028-02-29"},
		{15, lagos(2026, 12, 15), "2026-12-15"}, // today counts
		{5, lagos(2026, 12, 20), "2027-01-05"},
		{31, lagos(2026, 12, 31), "2026-12-31"},
		{31, lagos(2027, 1, 31), "2027-01-31"},
		{30, lagos(2027, 2, 28), "2027-02-28"}, // clamped date is today
	} {
		got := NextExpectedDate(tc.day, tc.today)
		if got.Format("2006-01-02") != tc.want || got.Location() != Lagos || got.Hour() != 0 {
			t.Errorf("NextExpectedDate(%d, %s) = %s, want %s 00:00 Lagos", tc.day, tc.today.Format("2006-01-02"), got, tc.want)
		}
	}
}

// A UTC clock late in the evening is already tomorrow in Lagos (UTC+1).
func TestNextExpectedDateUsesLagosDay(t *testing.T) {
	utc := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC) // 00:30 on the 15th in Lagos
	if got := NextExpectedDate(14, utc).Format("2006-01-02"); got != "2027-01-14" {
		t.Fatalf("got %s, want 2027-01-14 (the 14th has passed in Lagos)", got)
	}
}

func TestValidateSalaryDay(t *testing.T) {
	for _, d := range []int{0, 32, -1} {
		if !errors.Is(ValidateSalaryDay(d), ErrInvalidSalaryDay) {
			t.Errorf("day %d accepted", d)
		}
	}
	for _, d := range []int{1, 31} {
		if err := ValidateSalaryDay(d); err != nil {
			t.Errorf("day %d: %v", d, err)
		}
	}
}
