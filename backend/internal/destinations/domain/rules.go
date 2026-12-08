// Package domain holds the rules for wallets and beneficiaries.
package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxWallets       = 10
	MaxBeneficiaries = 20
	MaxWalletName    = 40
)

var (
	ErrWalletName    = errors.New("Give the wallet a name of up to 40 characters")
	ErrAccountNumber = errors.New("Enter the 10-digit account number")
)

// WalletName trims spaces and rejects empty, over-long or control-character names.
func WalletName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxWalletName {
		return "", ErrWalletName
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ErrWalletName
		}
	}
	return name, nil
}

var nuban = regexp.MustCompile(`^[0-9]{10}$`)

// AccountNumber checks a Nigerian (NUBAN) account number: exactly 10 digits.
func AccountNumber(raw string) (string, error) {
	n := strings.TrimSpace(raw)
	if !nuban.MatchString(n) {
		return "", ErrAccountNumber
	}
	return n, nil
}

// Progress is how far a balance is towards a target, 0-100 (whole percent,
// rounded down; integer maths).
func Progress(balance int64, target *int64) int {
	if target == nil || *target <= 0 || balance <= 0 {
		return 0
	}
	if balance >= *target {
		return 100
	}
	return int(balance * 100 / *target)
}

// WalletCategories and BeneficiaryCategories are the PRD's fixed lists
// (FR-09, FR-12), in display order. The database CHECKs the same values.
var (
	WalletCategories      = []string{"savings", "emergency", "rent", "bills", "education", "travel", "investment", "other"}
	BeneficiaryCategories = []string{"family", "personal", "rent", "utilities", "education", "bills", "other"}
)

const (
	MaxWalletDescription = 200
	MaxNickname          = 60
	MaxNarration         = 100
)

var ErrCategory = errors.New("Choose a category from the list")

// Category accepts only a value from the given list.
func Category(raw string, allowed []string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(raw))
	for _, a := range allowed {
		if c == a {
			return c, nil
		}
	}
	return "", ErrCategory
}

// Text trims and collapses spaces, and rejects text that is too long or has
// control characters. Empty is allowed: these fields are optional.
func Text(raw string, max int) (string, bool) {
	s := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(s) > max {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return s, true
}
