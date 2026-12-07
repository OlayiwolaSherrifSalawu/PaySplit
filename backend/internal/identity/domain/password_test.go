package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		pw  string
		err error
	}{
		{"abc1234", ErrPasswordTooShort},
		{"abcdefgh", ErrPasswordWeak}, // no digit
		{"12345678", ErrPasswordWeak}, // no letter
		{"abcdefg1", nil},
		{strings.Repeat("a", 128) + "1", ErrPasswordTooLong}, // 129
		{"pässwörd1", nil},                                   // multibyte letters count as letters, length in runes
		{"äöü1234", ErrPasswordTooShort},                     // 7 runes even though > 8 bytes
	}
	for _, tt := range tests {
		if err := ValidatePassword(tt.pw); !errors.Is(err, tt.err) {
			t.Errorf("ValidatePassword(%q) = %v, want %v", tt.pw, err, tt.err)
		}
	}
}
