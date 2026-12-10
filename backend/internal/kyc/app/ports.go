// Package app holds KYC's use cases. It talks to the database and the
// verification provider only through the ports below.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

var ErrNotFound = errors.New("kyc: not found")

// Applicant is the signed-in customer, as KYC needs them: the registered
// name is what the government record must match.
type Applicant struct {
	UserID              uuid.UUID
	FirstName, LastName string
	Email               string // passed on to the salary account provider
}

// RequestMeta is who-and-where, for the audit log.
type RequestMeta struct{ IP, UserAgent string }

// IdentityResult says whether the ID exists and which details match. It
// never carries the record itself.
type IdentityResult struct {
	Found, FirstNameMatch, LastNameMatch, DOBMatch bool
}

// SelfieResult is the provider's verdict on one selfie.
type SelfieResult struct {
	Live                bool
	LivenessProbability float64
	FaceMatch           bool
	MatchConfidence     float64
}

// IdentityVerifier checks an ID number against the registered name and the
// date of birth the customer typed. Provider outages return
// ErrProviderUnavailable, never a "not found".
type IdentityVerifier interface {
	VerifyIdentity(ctx context.Context, idType domain.IDType, number, first, last string, dob time.Time) (IdentityResult, error)
}

// SelfieChecker runs liveness and face match (selfie vs the ID's photo).
type SelfieChecker interface {
	CheckSelfie(ctx context.Context, idType domain.IDType, number string, jpeg []byte) (SelfieResult, error)
}

// Store persists cases, checks, audit events and outbox jobs.
type Store interface {
	InTx(ctx context.Context, fn func(Tx) error) error
	Tx
}

type Tx interface {
	GetCase(ctx context.Context, userID uuid.UUID) (domain.Case, error)
	GetCaseForUpdate(ctx context.Context, userID uuid.UUID) (domain.Case, error)
	SaveCase(ctx context.Context, c domain.Case, now time.Time) error
	RecordCheck(ctx context.Context, c Check) error
	Audit(ctx context.Context, e AuditEvent) error
	Enqueue(ctx context.Context, kind string, payload any) error
	Contact(ctx context.Context, userID uuid.UUID) (firstName, email string, err error)
	// FingerprintInUse: is this ID already bound to another user's case?
	FingerprintInUse(ctx context.Context, fingerprint []byte, except uuid.UUID) (bool, error)
	// CountChecksSince counts this user's provider calls (all outcomes).
	CountChecksSince(ctx context.Context, userID uuid.UUID, since time.Time) (int, error)
}

// Check is one provider call's outcome. Scores are numbers only; no
// personal data.
type Check struct {
	UserID          uuid.UUID
	Kind            string // identity | selfie
	IDType          domain.IDType
	Outcome, Reason string // passed | failed | error
	Scores          map[string]float64
	At              time.Time
}

type AuditEvent struct {
	UserID   uuid.UUID // the customer it's about
	AdminID  uuid.UUID // the admin who did it; zero when the customer did
	Action   string
	Meta     RequestMeta
	Metadata map[string]any
	At       time.Time
}
