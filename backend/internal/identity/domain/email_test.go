package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	long := strings.Repeat("a", 245) + "@mail.com" // 254 chars: the maximum
	tests := []struct {
		in, want string
		err      error
	}{
		{"  Ada@Mail.COM ", "ada@mail.com", nil},
		{long, long, nil},
		{"a" + long, "", ErrInvalidEmail},      // 255 chars
		{"Ada <a@x.com>", "", ErrInvalidEmail}, // display-name form
		{"no-at", "", ErrInvalidEmail},
		{"", "", ErrInvalidEmail},
		{"a@x.com, b@y.com", "", ErrInvalidEmail}, // two addresses
	}
	for _, tt := range tests {
		got, err := NormalizeEmail(tt.in)
		if !errors.Is(err, tt.err) || got != tt.want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q, %v", tt.in, got, err, tt.want, tt.err)
		}
	}
}

func TestValidateName(t *testing.T) {
	if got, err := ValidateName("  Adaeze "); err != nil || got != "Adaeze" {
		t.Errorf("ValidateName trims: got %q, %v", got, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("x", 101)} {
		if _, err := ValidateName(bad); !errors.Is(err, ErrInvalidName) {
			t.Errorf("ValidateName(%d chars) err = %v, want ErrInvalidName", len(bad), err)
		}
	}
}
