package app

import (
	"context"
	"errors"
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
}

func NewService(store Store, idv IdentityVerifier, sc SelfieChecker, now func() time.Time) *Service {
	return &Service{Store: store, IDV: idv, Selfie: sc, Now: now}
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
