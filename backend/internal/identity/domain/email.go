package domain

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidEmail = errors.New("enter a valid email address")
	ErrInvalidName  = errors.New("enter between 1 and 100 characters")
)

// maxEmailLen is the practical limit from RFC 5321 (a 254-character path).
const maxEmailLen = 254

// NormalizeEmail trims and lowercases an address and checks it is a single
// plain address. Lowercasing everywhere (plus citext in the database) makes
// "Ada@Mail.com" and "ada@mail.com" one account.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmailLen {
		return "", ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(email)
	// ParseAddress also accepts `Name <a@x.com>`; requiring the parsed address
	// to equal the whole input rejects display names and anything extra.
	if err != nil || addr.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

// ValidateName trims a first or last name and checks its length in runes
// (characters), not bytes, so names like "Ọlá" count correctly.
func ValidateName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > 100 {
		return "", ErrInvalidName
	}
	return s, nil
}
