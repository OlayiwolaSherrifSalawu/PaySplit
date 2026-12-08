package money_test

import (
	"errors"
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

func TestParseNaira(t *testing.T) {
	ok := map[string]int64{
		"5000":             500000,
		"5000.5":           500050,
		"5000.50":          500050,
		"0.01":             1,
		"1":                100,
		"9999999999999.99": 999999999999999,
	}
	for in, want := range ok {
		got, err := money.ParseNaira(in)
		if err != nil || got != want {
			t.Errorf("ParseNaira(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	bad := map[string]error{
		"":                     money.ErrInvalidAmount,
		"0":                    money.ErrNotPositive,
		"0.00":                 money.ErrNotPositive,
		"-5":                   money.ErrInvalidAmount,
		"1.234":                money.ErrInvalidAmount,
		"1e3":                  money.ErrInvalidAmount,
		" 5":                   money.ErrInvalidAmount,
		"5.":                   money.ErrInvalidAmount,
		".5":                   money.ErrInvalidAmount,
		"1,000":                money.ErrInvalidAmount,
		"12345678901234567890": money.ErrInvalidAmount,
		"NaN":                  money.ErrInvalidAmount,
	}
	for in, want := range bad {
		if _, err := money.ParseNaira(in); !errors.Is(err, want) {
			t.Errorf("ParseNaira(%q) err = %v; want %v", in, err, want)
		}
	}
}

func TestFormatNaira(t *testing.T) {
	cases := map[int64]string{0: "0.00", 1: "0.01", 500050: "5,000.50", 123456789: "1,234,567.89", -250: "-2.50", 100000000: "1,000,000.00"}
	for in, want := range cases {
		if got := money.FormatNaira(in); got != want {
			t.Errorf("FormatNaira(%d) = %q; want %q", in, got, want)
		}
	}
}

func TestKoboToDecimal(t *testing.T) {
	cases := map[int64]string{100050: "1000.50", 5: "0.05", -250: "-2.50", 0: "0.00"}
	for in, want := range cases {
		if got := money.KoboToDecimal(in); got != want {
			t.Errorf("KoboToDecimal(%d) = %q; want %q", in, got, want)
		}
	}
}
