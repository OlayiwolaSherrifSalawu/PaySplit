package argon2

import (
	"regexp"
	"testing"
	"time"
)

func TestHashVerifyRoundTrip(t *testing.T) {
	h := Default()
	phc, err := h.Hash("Salary2026")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := h.Verify(phc, "Salary2026")
	if err != nil || !ok {
		t.Fatalf("Verify = %v, %v; want true, nil", ok, err)
	}
}

func TestVerifyWrongPassword(t *testing.T) {
	h := Default()
	phc, _ := h.Hash("Salary2026")
	ok, err := h.Verify(phc, "salary2026")
	if err != nil || ok {
		t.Fatalf("Verify = %v, %v; want false, nil", ok, err)
	}
}

func TestHashIsSalted(t *testing.T) {
	h := Default()
	a, _ := h.Hash("same-password1")
	b, _ := h.Hash("same-password1")
	if a == b {
		t.Fatal("same password produced the same hash: salt missing")
	}
}

func TestHashFormat(t *testing.T) {
	phc, _ := Default().Hash("Salary2026")
	re := regexp.MustCompile(`^\$argon2id\$v=19\$m=19456,t=2,p=1\$[A-Za-z0-9+/]+\$[A-Za-z0-9+/]+$`)
	if !re.MatchString(phc) {
		t.Fatalf("PHC string %q has the wrong format", phc)
	}
}

// Raising the cost settings later must not lock out existing users: each
// hash carries the settings it was made with.
func TestVerifyUsesStoredParams(t *testing.T) {
	old := Hasher{Memory: 8192, Time: 1, Threads: 1}
	phc, _ := old.Hash("Salary2026")
	ok, err := Default().Verify(phc, "Salary2026")
	if err != nil || !ok {
		t.Fatalf("Verify with new defaults = %v, %v; want true, nil", ok, err)
	}
}

func TestVerifyMalformed(t *testing.T) {
	for _, bad := range []string{
		"$argon2id$garbage",
		"$bcrypt$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=x,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$aGFzaA",
		"$argon2id$v=19$m=19456,t=0,p=1$c2FsdA$aGFzaA", // zero cost settings
		"$argon2id$v=19$m=19456,t=2,p=0$c2FsdA$aGFzaA",
	} {
		if _, err := Default().Verify(bad, "pw"); err == nil {
			t.Errorf("Verify(%q) err = nil, want error", bad)
		}
	}
}

// Each hash allocates Memory KiB (19 MiB by default). Without a cap, a burst
// of signups/logins could exhaust a 512 MB instance, so only MaxConcurrent
// hashes run at once and the rest wait.
func TestHashingConcurrencyIsCapped(t *testing.T) {
	// Occupy every slot, as if MaxConcurrent hashes were already running.
	for i := 0; i < MaxConcurrent; i++ {
		slots <- struct{}{}
	}
	done := make(chan struct{})
	go func() {
		_, _ = Hasher{Memory: 1024, Time: 1, Threads: 1}.Hash("Salary2026")
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("Hash ran while all slots were taken")
	case <-time.After(100 * time.Millisecond):
	}
	<-slots // free one slot: the waiting hash may now run
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Hash did not run after a slot freed")
	}
	for i := 1; i < MaxConcurrent; i++ {
		<-slots
	}
}
