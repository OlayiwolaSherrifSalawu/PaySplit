package sealed_test

import (
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/sealed"
)

var key = []byte("test-key-test-key-test-key-test-key")

func TestSealRoundTrip(t *testing.T) {
	s, err := sealed.Seal(key, "70123456789")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sealed.Open(key, s); err != nil || got != "70123456789" {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestOpenWrongKeyFails(t *testing.T) {
	s, _ := sealed.Seal(key, "70123456789")
	if _, err := sealed.Open([]byte("another-key-another-key-another-key"), s); err == nil {
		t.Fatal("Open with the wrong key succeeded")
	}
	if _, err := sealed.Open(key, s[:len(s)-2]+"AA"); err == nil {
		t.Fatal("Open of tampered ciphertext succeeded")
	}
	if _, err := sealed.Open(key, "not base64!"); err == nil {
		t.Fatal("Open of garbage succeeded")
	}
}

func TestSealIsRandomised(t *testing.T) {
	a, _ := sealed.Seal(key, "70123456789")
	b, _ := sealed.Seal(key, "70123456789")
	if a == b {
		t.Fatal("two seals of the same number are identical: the nonce isn't random")
	}
}
