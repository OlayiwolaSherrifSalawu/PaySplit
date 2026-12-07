package domain

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestNewTokenUniqueAndHashed(t *testing.T) {
	raw1, hash1, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	raw2, _, _ := NewToken()
	if raw1 == raw2 {
		t.Fatal("two tokens are equal")
	}
	if len(hash1) != 32 {
		t.Fatalf("hash length = %d, want 32 (SHA-256)", len(hash1))
	}
	if !bytes.Equal(HashToken(raw1), hash1) {
		t.Fatal("HashToken(raw) != hash returned by NewToken")
	}
	if strings.ContainsAny(raw1, "=+/") {
		t.Fatalf("raw token %q is not URL-safe base64 without padding", raw1)
	}
	if len(raw1) != 43 { // 32 bytes -> 43 base64url chars
		t.Fatalf("raw token length = %d, want 43", len(raw1))
	}
}

func TestTokenPurposeTTL(t *testing.T) {
	if PurposeVerifyEmail.TTL() != 24*time.Hour || PurposeResetPassword.TTL() != time.Hour {
		t.Fatalf("TTL verify=%v reset=%v", PurposeVerifyEmail.TTL(), PurposeResetPassword.TTL())
	}
}
