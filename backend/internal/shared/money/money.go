// Package money converts between kobo (int64, how PaySplit stores money) and
// naira text (how people and providers write it). It uses integer maths only:
// float64 can't hold most decimal fractions exactly (0.1 + 0.2 != 0.3), and a
// rounding error in a balance is a real loss for someone.
package money

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrInvalidAmount = errors.New("money: enter an amount like 5000 or 5000.50")
	ErrNotPositive   = errors.New("money: amount must be more than zero")
)

// Up to 13 naira digits keeps kobo far below the int64 limit (9.2e18).
var nairaPattern = regexp.MustCompile(`^([0-9]{1,13})(?:\.([0-9]{1,2}))?$`)

// ParseNaira turns "5000.5" into 500050 kobo. It rejects signs, spaces,
// exponents, thousands separators and more than two decimal places, so an
// amount is only ever read one way.
func ParseNaira(s string) (int64, error) {
	m := nairaPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, ErrInvalidAmount
	}
	naira, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	frac := (m[2] + "00")[:2] // "5" means 50 kobo, not 5
	kobo, _ := strconv.ParseInt(frac, 10, 64)
	total := naira*100 + kobo
	if total <= 0 {
		return 0, ErrNotPositive
	}
	return total, nil
}

// KoboToDecimal renders kobo the way providers expect it: 100050 -> "1000.50".
func KoboToDecimal(kobo int64) string {
	sign, abs := split(kobo)
	return sign + strconv.FormatUint(abs/100, 10) + "." + twoDigits(abs%100)
}

// FormatNaira renders kobo for people: 500050 -> "5,000.50".
func FormatNaira(kobo int64) string {
	sign, abs := split(kobo)
	whole := strconv.FormatUint(abs/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return sign + b.String() + "." + twoDigits(abs%100)
}

// split works on uint64 so even math.MinInt64 has a magnitude.
func split(kobo int64) (string, uint64) {
	if kobo < 0 {
		return "-", uint64(-(kobo + 1)) + 1
	}
	return "", uint64(kobo)
}

func twoDigits(n uint64) string {
	if n < 10 {
		return "0" + strconv.FormatUint(n, 10)
	}
	return strconv.FormatUint(n, 10)
}
