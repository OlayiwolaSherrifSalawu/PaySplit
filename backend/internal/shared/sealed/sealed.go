// Package sealed encrypts a short secret (a BVN or NIN) so it can wait in a
// job payload without being readable by anyone who sees the jobs table.
//
// AES-256-GCM is authenticated encryption: tampering with the ciphertext makes
// Open fail instead of returning a different number. Each Seal uses a fresh
// random nonce, so sealing the same number twice gives different output.
package sealed

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

var ErrCannotOpen = errors.New("sealed: cannot open")

// The label keeps this key separate from other uses of the same secret
// (the KYC fingerprint is an HMAC with the raw key).
const label = "paysplit-seal-v1"

func aead(key []byte) (cipher.AEAD, error) {
	k := sha256.Sum256(append([]byte(label), key...))
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Seal returns base64url(nonce || ciphertext).
func Seal(key []byte, plaintext string) (string, error) {
	g, err := aead(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(g.Seal(nonce, nonce, []byte(plaintext), nil)), nil
}

// Open reverses Seal. A wrong key or changed bytes give ErrCannotOpen.
func Open(key []byte, s string) (string, error) {
	g, err := aead(key)
	if err != nil {
		return "", err
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(raw) < g.NonceSize() {
		return "", ErrCannotOpen
	}
	out, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], nil)
	if err != nil {
		return "", ErrCannotOpen
	}
	return string(out), nil
}
