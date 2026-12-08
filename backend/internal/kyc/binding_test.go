package kyc_test

import (
	"context"
	"errors"
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
)

// Audit H1: the selfie used to be tied to the verified ID only by type and
// last 4 digits. Someone could pass identity with a victim's NIN, then pass
// the selfie with their OWN NIN ending in the same 4 digits, and get
// approved in the victim's name. Now the full ID's keyed fingerprint must
// match, and the provider is never called for a different ID.
func TestSelfieSameLast4DifferentIDRefused(t *testing.T) {
	e := newEnv(t)
	a := e.identified(t) // NIN 70123456789
	_, err := e.svc.SubmitSelfie(context.Background(), a, "nin", "12345676789", jpeg, meta)
	fieldErr(t, err, "number")
	if e.selfie.calls != 0 {
		t.Fatalf("provider called %d times for a different ID", e.selfie.calls)
	}
}

// Audit M3: one national ID verifies one account. A second account using
// the same ID fails with id_in_use (counted, so it can't be used to probe
// endlessly) and Dojah isn't even called.
func TestOneIDOneAccount(t *testing.T) {
	e := newEnv(t)
	first := e.profiled(t)
	if _, err := e.svc.SubmitIdentity(context.Background(), first, "nin", nin, dob, meta); err != nil {
		t.Fatal(err)
	}
	second := e.profiled(t)
	v, err := e.svc.SubmitIdentity(context.Background(), second, "nin", nin, dob, meta)
	if err != nil {
		t.Fatal(err)
	}
	if v.LastFailure != "id_in_use" || v.AttemptsLeft != 2 || v.NextStep != "identity" {
		t.Fatalf("second account view = %+v", v)
	}
	if e.idv.calls != 1 {
		t.Fatalf("provider calls = %d, want 1 (none for the duplicate)", e.idv.calls)
	}
}

// Audit M2: every submission is a paid Dojah call, and provider errors are
// not counted as attempts. So calls are capped per user: 10 per hour.
func TestProviderCallsCappedPerUser(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	e.idv.err = app.ErrProviderUnavailable
	for i := 0; i < 10; i++ {
		if _, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta); !errors.Is(err, app.ErrProviderUnavailable) {
			t.Fatalf("call %d: err = %v", i+1, err)
		}
	}
	if _, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta); !errors.Is(err, app.ErrTooManyChecks) {
		t.Fatalf("11th call: err = %v, want ErrTooManyChecks", err)
	}
	if e.idv.calls != 10 {
		t.Fatalf("provider calls = %d, want 10", e.idv.calls)
	}
}

// If the client hangs up mid-call, the provider error must still be
// recorded (it counts toward the cap above). It used to be written with the
// cancelled request context and silently lost.
func TestProviderErrorRecordedAfterClientCancels(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	ctx, cancel := context.WithCancel(context.Background())
	e.idv.err = app.ErrProviderUnavailable
	e.idv.onCall = cancel
	_, _ = e.svc.SubmitIdentity(ctx, a, "nin", nin, dob, meta)
	if n := e.count(t, `SELECT count(*) FROM kyc_checks WHERE user_id = $1 AND outcome = 'error'`, a.UserID); n != 1 {
		t.Fatalf("error checks = %d, want 1", n)
	}
}
