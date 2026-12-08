package mask_test

import (
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/mask"
)

func TestMaskAccountNumber(t *testing.T) {
	for in, want := range map[string]string{
		"1234567890": "******7890",
		"12345":      "******2345",
		"1234":       "****",
		"12":         "****",
		"":           "****",
	} {
		if got := mask.AccountNumber(in); got != want {
			t.Errorf("AccountNumber(%q) = %q; want %q", in, got, want)
		}
	}
}
