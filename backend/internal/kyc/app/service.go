package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// ProviderTimeout bounds each identity or selfie submission's provider work
// (the selfie makes two calls). The case row stays locked meanwhile, and the
// HTTP server's WriteTimeout is 30s, so this must stay well under that.
const ProviderTimeout = 20 * time.Second

type Service struct {
	Store  Store
	IDV    IdentityVerifier
	Selfie SelfieChecker
	Now    func() time.Time
	// IDKey is the secret for ID fingerprints (HMAC-SHA256 of the full ID
	// number). Never logged; rotating it orphans existing fingerprints.
	IDKey []byte
	// TestIDs are the provider's published sandbox IDs, set only while KYC
	// runs on a sandbox. Any number of accounts may verify with one; every
	// other ID verifies one account.
	TestIDs []domain.TestID
}

func NewService(store Store, idv IdentityVerifier, sc SelfieChecker, idKey []byte, now func() time.Time) *Service {
	return &Service{Store: store, IDV: idv, Selfie: sc, IDKey: idKey, Now: now}
}

// idFingerprint is the fingerprint stored for the ID a customer verifies
// with. It is unique across accounts (one ID, one account), so for a shared
// sandbox test ID the customer is mixed in: each account gets its own.
func (s *Service) idFingerprint(userID uuid.UUID, t domain.IDType, number string) []byte {
	if slices.Contains(s.TestIDs, domain.TestID{Type: t, Number: number}) {
		return domain.Fingerprint(s.IDKey, t, number+":"+userID.String())
	}
	return domain.Fingerprint(s.IDKey, t, number)
}

// sameID reports whether this is the ID behind the stored fingerprint. The
// plain form is accepted too: a customer may have verified with a test ID
// before it was listed in TestIDs.
func (s *Service) sameID(userID uuid.UUID, t domain.IDType, number string, stored []byte) bool {
	return domain.SameID(s.idFingerprint(userID, t, number), stored) ||
		domain.SameID(domain.Fingerprint(s.IDKey, t, number), stored)
}

// Per-user caps on provider calls (every outcome, errors included): each is
// a paid Dojah lookup, and provider errors don't count as attempts, so
// without a cap a client could make unlimited calls.
var checkWindows = []struct {
	length time.Duration
	limit  int
}{{time.Hour, 10}, {24 * time.Hour, 20}}

// underCheckCap returns ErrTooManyChecks when the user has used their
// provider calls for now. Called under the case row lock.
func (s *Service) underCheckCap(ctx context.Context, tx Tx, userID uuid.UUID) error {
	now := s.Now()
	for _, w := range checkWindows {
		n, err := tx.CountChecksSince(ctx, userID, now.Add(-w.length))
		if err != nil {
			return err
		}
		if n >= w.limit {
			return ErrTooManyChecks
		}
	}
	return nil
}

// View is what the client sees: status, next step and masked details only.
type View struct {
	Status       string `json:"status"`
	NextStep     string `json:"nextStep"`
	Country      string `json:"country"`
	PhoneMasked  string `json:"phoneMasked"`
	IDType       string `json:"idType"`
	IDMasked     string `json:"idMasked"`
	AttemptsLeft int    `json:"attemptsLeft"`
	LastFailure  string `json:"lastFailure"`
}

func viewOf(c domain.Case) View {
	return View{
		Status: string(c.Status), NextStep: c.NextStep(), Country: c.Country,
		PhoneMasked: domain.MaskPhone(c.Phone), IDType: string(c.IDType), IDMasked: domain.MaskID(c.IDLast4),
		AttemptsLeft: c.AttemptsLeft(), LastFailure: c.LastFailure,
	}
}

func newCase(userID uuid.UUID) domain.Case {
	return domain.Case{UserID: userID, Status: domain.StatusNotStarted}
}

// Status returns the customer's verification view; no row yet means "not started".
func (s *Service) Status(ctx context.Context, userID uuid.UUID) (View, error) {
	c, err := s.Store.GetCase(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return viewOf(newCase(userID)), nil
	}
	if err != nil {
		return View{}, err
	}
	return viewOf(c), nil
}

func (s *Service) audit(ctx context.Context, tx Tx, a Applicant, action string, meta RequestMeta, md map[string]any) error {
	return tx.Audit(ctx, AuditEvent{UserID: a.UserID, Action: action, Meta: meta, Metadata: md, At: s.Now()})
}
