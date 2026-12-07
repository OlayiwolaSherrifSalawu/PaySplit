// Package argon2 hashes passwords with Argon2id, the memory-hard algorithm
// OWASP recommends first. It implements the identity app's PasswordHasher port.
package argon2

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	saltLen = 16
	keyLen  = 32
)

var errMalformed = errors.New("argon2: malformed hash")

// MaxConcurrent caps how many hashes run at once. Each one allocates Memory
// KiB (19 MiB by default), so 4 slots bound hashing to ~76 MiB even if a
// burst of signups or logins arrives; extra callers wait their turn instead
// of pushing a 512 MB instance out of memory.
const MaxConcurrent = 4

var slots = make(chan struct{}, MaxConcurrent)

// idKey is argon2.IDKey behind the concurrency cap.
func idKey(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey(password, salt, time, memory, threads, keyLen)
}

// Hasher holds the cost settings for NEW hashes. Memory is in KiB.
type Hasher struct {
	Memory  uint32
	Time    uint32
	Threads uint8
}

// Default is OWASP's minimum Argon2id setting: 19 MiB, 2 passes, 1 thread.
// About 30-50 ms per hash: unnoticeable at login, very costly to brute-force,
// and light enough for Render's 512 MB free instance.
func Default() Hasher { return Hasher{Memory: 19456, Time: 2, Threads: 1} }

// Hash returns a PHC string: $argon2id$v=19$m=..,t=..,p=..$<salt>$<hash>.
// The salt and settings travel inside the string, so nothing else is stored.
func (h Hasher) Hash(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := idKey([]byte(password), salt, h.Time, h.Memory, h.Threads, keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.Memory, h.Time, h.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify recomputes the hash with the settings and salt stored in phc and
// compares in constant time. A wrong password is (false, nil); only a
// corrupt stored hash returns an error.
func (h Hasher) Verify(phc, password string) (bool, error) {
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, hash
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errMalformed
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformed
	}
	var p Hasher
	// Zero settings would make argon2.IDKey panic, so treat them as corrupt.
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil ||
		p.Time < 1 || p.Threads < 1 {
		return false, errMalformed
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errMalformed
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errMalformed
	}
	got := idKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(len(want)))
	// Constant time: response timing can't reveal how many bytes matched.
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
