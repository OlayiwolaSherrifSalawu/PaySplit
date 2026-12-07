package domain

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// The same rules are shown on the registration form; this is the authority.
var (
	ErrPasswordTooShort = errors.New("use at least 8 characters")
	ErrPasswordTooLong  = errors.New("use at most 128 characters")
	ErrPasswordWeak     = errors.New("include at least one letter and one digit")
)

const (
	minPasswordLen = 8
	maxPasswordLen = 128 // bounds hashing work an attacker can force per request
)

func ValidatePassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	switch {
	case n < minPasswordLen:
		return ErrPasswordTooShort
	case n > maxPasswordLen:
		return ErrPasswordTooLong
	}
	var letter, digit bool
	for _, r := range pw {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	if !letter || !digit {
		return ErrPasswordWeak
	}
	return nil
}
