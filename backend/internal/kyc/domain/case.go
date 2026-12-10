package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// MaxAttempts is how many failed tries each step allows before the case is
// rejected. Each try costs a real provider call, and unlimited retries would
// let someone guess dates of birth.
const MaxAttempts = 3

var (
	ErrWrongStep  = errors.New("kyc: that step isn't available yet")
	ErrCaseClosed = errors.New("kyc: verification is already finished")
)

// Case is one customer's verification. Only outcomes are kept: the ID's last
// four digits for display, never the full number, photo or date of birth.
type Case struct {
	UserID           uuid.UUID
	Country, Phone   string
	Status           Status
	IDType           IDType
	IDLast4          string
	IDFingerprint    []byte // HMAC of the full ID that passed; see Fingerprint
	IdentityPassedAt *time.Time
	SelfiePassedAt   *time.Time
	ApprovedAt       *time.Time
	IdentityAttempts int
	SelfieAttempts   int
	LastFailure      string
}

func (c *Case) closed() bool {
	return c.Status == StatusApproved || c.Status == StatusRejected || c.Status == StatusPendingReview
}

// SaveProfile sets country and phone (already validated). It may be edited
// until the case closes, without losing steps already passed.
func (c *Case) SaveProfile(country, phone string, _ time.Time) error {
	if c.closed() {
		return ErrCaseClosed
	}
	c.Country, c.Phone = country, phone
	if c.Status == StatusNotStarted {
		c.Status = StatusInProgress
	}
	return nil
}

// IdentityOpen reports whether the identity step can be submitted now, so the
// app can refuse before paying for a provider call.
func (c Case) IdentityOpen() error { return c.identityOpen() }

// SelfieOpen is IdentityOpen for the selfie step.
func (c Case) SelfieOpen() error { return c.selfieOpen() }

func (c *Case) identityOpen() error {
	switch {
	case c.closed():
		return ErrCaseClosed
	case c.Country == "" || c.IdentityPassedAt != nil:
		return ErrWrongStep
	}
	return nil
}

func (c *Case) selfieOpen() error {
	switch {
	case c.closed():
		return ErrCaseClosed
	case c.IdentityPassedAt == nil || c.SelfiePassedAt != nil:
		return ErrWrongStep
	}
	return nil
}

func (c *Case) IdentityPassed(t IDType, last4 string, fingerprint []byte, now time.Time) error {
	if err := c.identityOpen(); err != nil {
		return err
	}
	c.IDType, c.IDLast4, c.IDFingerprint, c.IdentityPassedAt = t, last4, fingerprint, &now
	c.Status, c.LastFailure = StatusInProgress, ""
	return nil
}

func (c *Case) IdentityFailed(reason string, _ time.Time) error {
	if err := c.identityOpen(); err != nil {
		return err
	}
	c.IdentityAttempts++
	c.fail(reason, c.IdentityAttempts)
	return nil
}

// SelfiePassed is the last mandatory check, so it approves the case.
func (c *Case) SelfiePassed(now time.Time) error {
	if err := c.selfieOpen(); err != nil {
		return err
	}
	c.SelfiePassedAt, c.ApprovedAt = &now, &now
	c.Status, c.LastFailure = StatusApproved, ""
	return nil
}

func (c *Case) SelfieFailed(reason string, _ time.Time) error {
	if err := c.selfieOpen(); err != nil {
		return err
	}
	c.SelfieAttempts++
	c.fail(reason, c.SelfieAttempts)
	return nil
}

func (c *Case) fail(reason string, attempts int) {
	c.LastFailure = reason
	if attempts >= MaxAttempts {
		c.Status = StatusRejected
		return
	}
	c.Status = StatusActionRequired
}

// NextStep tells the client which screen to show. It's derived from which
// steps have passed, so a returning user never repeats a passed step.
func (c Case) NextStep() string {
	switch {
	case c.Status == StatusRejected:
		return "support"
	case c.Status == StatusPendingReview:
		return "wait"
	case c.Status == StatusApproved:
		return "done"
	case c.Country == "":
		return "profile"
	case c.IdentityPassedAt == nil:
		return "identity"
	}
	return "selfie"
}

// AttemptsLeft is for the current step.
func (c Case) AttemptsLeft() int {
	used := c.IdentityAttempts
	if c.IdentityPassedAt != nil {
		used = c.SelfieAttempts
	}
	return max(MaxAttempts-used, 0)
}
