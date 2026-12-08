// Package fake is a deterministic KYC provider for development without
// Dojah keys. It mirrors the Dojah sandbox's test identity (John Musa, born
// 1982-01-01) but runs OUR name and date comparison, so a developer can
// still see a mismatch. Tests use programmable stubs instead.
package fake

import (
	"context"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

type Provider struct{}

var (
	_         app.IdentityVerifier = Provider{}
	_         app.SelfieChecker    = Provider{}
	recordDOB                      = time.Date(1982, 1, 1, 0, 0, 0, 0, time.UTC)
)

func (Provider) VerifyIdentity(_ context.Context, _ domain.IDType, _, first, last string, dob time.Time) (app.IdentityResult, error) {
	f, l := domain.NamesMatch("John", "Musa", first, last)
	return app.IdentityResult{Found: true, FirstNameMatch: f, LastNameMatch: l, DOBMatch: dob.Equal(recordDOB)}, nil
}

func (Provider) CheckSelfie(context.Context, domain.IDType, string, []byte) (app.SelfieResult, error) {
	return app.SelfieResult{Live: true, LivenessProbability: 98, FaceMatch: true, MatchConfidence: 99.9}, nil
}
