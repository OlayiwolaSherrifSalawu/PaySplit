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
