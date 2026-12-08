package domain

import "strings"

// MaskID shows only the last four digits of an 11-digit ID: *******6789.
func MaskID(last4 string) string {
	if last4 == "" {
		return ""
	}
	return strings.Repeat("*", 7) + last4
}

// MaskPhone keeps the country code and last four digits: +234******4567.
func MaskPhone(e164 string) string {
	if len(e164) < 8 {
		return ""
	}
	return e164[:4] + strings.Repeat("*", len(e164)-8) + e164[len(e164)-4:]
}
