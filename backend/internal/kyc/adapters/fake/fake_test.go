package fake

import (
	"context"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

func TestFakeProvider(t *testing.T) {
	p := Provider{}
	born := time.Date(1982, 1, 1, 0, 0, 0, 0, time.UTC)
	r, err := p.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born)
	if err != nil || !r.Found || !r.FirstNameMatch || !r.LastNameMatch || !r.DOBMatch {
		t.Fatalf("John Musa: %+v, %v", r, err)
	}
	r, _ = p.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "Ada", "Obi", born)
	if r.FirstNameMatch || r.LastNameMatch || !r.Found {
		t.Fatalf("Ada Obi: %+v", r)
	}
	s, err := p.CheckSelfie(context.Background(), domain.IDTypeNIN, "70123456789", nil)
	if err != nil || !s.Live || s.LivenessProbability != 98 || !s.FaceMatch || s.MatchConfidence != 99.9 {
		t.Fatalf("selfie: %+v, %v", s, err)
	}
}
