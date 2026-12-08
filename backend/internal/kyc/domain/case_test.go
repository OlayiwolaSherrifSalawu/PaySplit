package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

var t0 = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func profiled(t *testing.T) *Case {
	t.Helper()
	c := &Case{UserID: uuid.New(), Status: StatusNotStarted}
	if err := c.SaveProfile("NG", "+2348031234567", t0); err != nil {
		t.Fatal(err)
	}
	return c
}

func want(t *testing.T, c *Case, status Status, next string) {
	t.Helper()
	if c.Status != status || c.NextStep() != next {
		t.Fatalf("status/next = %s/%s, want %s/%s", c.Status, c.NextStep(), status, next)
	}
}

func TestCaseHappyPath(t *testing.T) {
	c := &Case{Status: StatusNotStarted}
	want(t, c, StatusNotStarted, "profile")
	if err := c.SaveProfile("NG", "+2348031234567", t0); err != nil {
		t.Fatal(err)
	}
	want(t, c, StatusInProgress, "identity")
	if err := c.IdentityPassed(IDTypeNIN, "6789", []byte("fp"), t0); err != nil {
		t.Fatal(err)
	}
	want(t, c, StatusInProgress, "selfie")
	if c.IDType != IDTypeNIN || c.IDLast4 != "6789" || c.IdentityPassedAt == nil {
		t.Fatalf("case = %+v", c)
	}
	if err := c.SelfiePassed(t0); err != nil {
		t.Fatal(err)
	}
	want(t, c, StatusApproved, "done")
	if c.ApprovedAt == nil || c.SelfiePassedAt == nil {
		t.Fatalf("ApprovedAt/SelfiePassedAt not set: %+v", c)
	}
}

func TestIdentityFailuresThenRejected(t *testing.T) {
	c := profiled(t)
	for i := 1; i <= 2; i++ {
		if err := c.IdentityFailed("name_mismatch", t0); err != nil {
			t.Fatal(err)
		}
		want(t, c, StatusActionRequired, "identity")
		if c.AttemptsLeft() != MaxAttempts-i || c.LastFailure != "name_mismatch" {
			t.Fatalf("after %d: attemptsLeft=%d lastFailure=%q", i, c.AttemptsLeft(), c.LastFailure)
		}
	}
	if err := c.IdentityFailed("dob_mismatch", t0); err != nil {
		t.Fatal(err)
	}
	want(t, c, StatusRejected, "support")
}

func TestSelfieFailuresThenRejected(t *testing.T) {
	c := profiled(t)
	_ = c.IdentityPassed(IDTypeBVN, "2222", []byte("fp"), t0)
	for i := 1; i <= 2; i++ {
		_ = c.SelfieFailed("not_live", t0)
		want(t, c, StatusActionRequired, "selfie")
		if c.AttemptsLeft() != MaxAttempts-i {
			t.Fatalf("attemptsLeft = %d", c.AttemptsLeft())
		}
	}
	_ = c.SelfieFailed("face_mismatch", t0)
	want(t, c, StatusRejected, "support")
}

func TestRetryAfterFailurePasses(t *testing.T) {
	c := profiled(t)
	_ = c.IdentityFailed("dob_mismatch", t0)
	if err := c.IdentityPassed(IDTypeNIN, "6789", []byte("fp"), t0); err != nil {
		t.Fatal(err)
	}
	want(t, c, StatusInProgress, "selfie")
	if c.LastFailure != "" {
		t.Fatalf("LastFailure = %q, want cleared", c.LastFailure)
	}
}

func TestStepOrder(t *testing.T) {
	c := &Case{Status: StatusNotStarted}
	if err := c.IdentityPassed(IDTypeNIN, "6789", []byte("fp"), t0); !errors.Is(err, ErrWrongStep) {
		t.Fatalf("identity before profile: %v", err)
	}
	c = profiled(t)
	if err := c.SelfiePassed(t0); !errors.Is(err, ErrWrongStep) {
		t.Fatalf("selfie before identity: %v", err)
	}
	if err := c.SelfieFailed("not_live", t0); !errors.Is(err, ErrWrongStep) {
		t.Fatalf("selfie failure before identity: %v", err)
	}
	_ = c.IdentityPassed(IDTypeNIN, "6789", []byte("fp"), t0)
	if err := c.IdentityPassed(IDTypeNIN, "6789", []byte("fp"), t0); !errors.Is(err, ErrWrongStep) {
		t.Fatalf("identity twice: %v", err)
	}
	if err := c.IdentityFailed("name_mismatch", t0); !errors.Is(err, ErrWrongStep) {
		t.Fatalf("identity failure after pass: %v", err)
	}
}

func TestClosedCases(t *testing.T) {
	approved := profiled(t)
	_ = approved.IdentityPassed(IDTypeNIN, "6789", []byte("fp"), t0)
	_ = approved.SelfiePassed(t0)
	rejected := profiled(t)
	for i := 0; i < MaxAttempts; i++ {
		_ = rejected.IdentityFailed("not_found", t0)
	}
	for _, c := range []*Case{approved, rejected} {
		for name, err := range map[string]error{
			"profile":  c.SaveProfile("NG", "+2348031234567", t0),
			"identity": c.IdentityFailed("x", t0),
			"selfie":   c.SelfieFailed("x", t0),
		} {
			if !errors.Is(err, ErrCaseClosed) {
				t.Errorf("%s on %s: %v, want ErrCaseClosed", name, c.Status, err)
			}
		}
	}
}

func TestProfileEditableUntilApproved(t *testing.T) {
	c := profiled(t)
	_ = c.IdentityPassed(IDTypeNIN, "6789", []byte("fp"), t0)
	if err := c.SaveProfile("NG", "+2348099999999", t0); err != nil {
		t.Fatal(err)
	}
	if c.IdentityPassedAt == nil || c.NextStep() != "selfie" || c.Phone != "+2348099999999" {
		t.Fatalf("case = %+v next=%s", c, c.NextStep())
	}
}
