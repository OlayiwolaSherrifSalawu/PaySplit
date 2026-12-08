package domain

import (
	"errors"
	"regexp"
	"strings"
)

// Country is a supported onboarding country. Adding one is a data change
// here plus its phone rule; the onboarding flow itself doesn't change.
type Country struct {
	Name    string
	Enabled bool
}

var Countries = map[string]Country{
	"NG": {Name: "Nigeria", Enabled: true},
}

var (
	ErrUnsupportedCountry = errors.New("PaySplit isn't available in that country yet")
	ErrInvalidPhone       = errors.New("Enter a valid mobile number")
)

// Nigerian mobile numbers: 070x, 080x, 081x, 090x, 091x… = [789][01] + 8 digits.
var ngPhone = regexp.MustCompile(`^(?:\+?234|0)([789][01][0-9]{8})$`)

// NormalizePhone validates a phone number for the country and returns it in
// E.164 form (+234…). Spaces and dashes are ignored.
func NormalizePhone(country, raw string) (string, error) {
	if c, ok := Countries[country]; !ok || !c.Enabled {
		return "", ErrUnsupportedCountry
	}
	clean := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(raw))
	m := ngPhone.FindStringSubmatch(clean)
	if m == nil {
		return "", ErrInvalidPhone
	}
	return "+234" + m[1], nil
}
