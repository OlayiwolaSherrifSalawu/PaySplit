package domain

import (
	"crypto/hmac"
	"crypto/sha256"
)

// Fingerprint identifies a full ID number without storing it:
// HMAC-SHA256(key, "type:number"). Equal IDs give equal fingerprints, so the
// selfie can be tied to the exact ID that passed, and one ID can verify only
// one account. A plain hash would not do: there are only 10^11 possible
// NINs, so anyone with the database could hash them all; with a secret key
// they can't.
func Fingerprint(key []byte, t IDType, number string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(string(t) + ":" + number))
	return m.Sum(nil)
}

// SameID reports whether a fingerprint matches, in constant time.
func SameID(a, b []byte) bool { return len(a) > 0 && hmac.Equal(a, b) }

// TestID is an ID number the provider publishes for its sandbox.
type TestID struct {
	Type   IDType
	Number string
}
