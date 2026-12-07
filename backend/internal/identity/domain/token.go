package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"
)

// TokenPurpose stops a token made for one job being used for another: a
// reset link can't verify an email and vice versa (the DB query matches on it).
type TokenPurpose string

const (
	PurposeVerifyEmail   TokenPurpose = "verify_email"
	PurposeResetPassword TokenPurpose = "reset_password"
)

// TTL is how long a link stays valid. Reset is short because a reset link
// is as powerful as the password itself.
func (p TokenPurpose) TTL() time.Duration {
	if p == PurposeResetPassword {
		return time.Hour
	}
	return 24 * time.Hour
}

// NewToken returns a random token for a cookie or email link, and the hash
// we store. 32 bytes from crypto/rand (256 bits) can't be guessed, so a fast
// hash like SHA-256 is safe here, unlike for passwords.
func NewToken() (raw string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b) // URL-safe, no padding
	return raw, HashToken(raw), nil
}

// HashToken is what we look tokens up by. Only the hash is ever stored.
func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
