//go:build sandbox

// Contract test against the REAL Dojah sandbox. Opt-in only (never in CI):
//
//	cd backend && set -a && . ../.env && set +a && \
//	  KYC_SANDBOX_IMAGE=/path/to/face.jpg go test -tags sandbox -run Sandbox -v ./internal/kyc/adapters/dojah
//
// The sandbox returns canned answers, so this checks response SHAPES (our
// parsing), not verification logic.
package dojah

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

func sandboxClient(t *testing.T) *Client {
	id, key := os.Getenv("DOJAH_APP_ID"), os.Getenv("DOJAH_SECRET_KEY")
	if id == "" || key == "" {
		t.Skip("DOJAH_APP_ID / DOJAH_SECRET_KEY not set")
	}
	base := os.Getenv("DOJAH_BASE_URL")
	if base == "" {
		base = "https://sandbox.dojah.io"
	}
	return New(base, id, key)
}

func TestSandboxIdentity(t *testing.T) {
	c := sandboxClient(t)
	born := time.Date(1982, 1, 1, 0, 0, 0, 0, time.UTC)
	nin, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born)
	t.Logf("NIN: %+v, %v", nin, err)
	if err != nil || !nin.Found || !nin.FirstNameMatch || !nin.LastNameMatch || !nin.DOBMatch {
		t.Errorf("NIN John Musa 1982-01-01 should fully match in sandbox")
	}
	bvn, err := c.VerifyIdentity(context.Background(), domain.IDTypeBVN, "22222222222", "John", "Musa", born)
	t.Logf("BVN: %+v, %v", bvn, err)
	if err != nil || !bvn.Found {
		t.Errorf("BVN validate failed")
	}
}

func TestSandboxSelfie(t *testing.T) {
	c := sandboxClient(t)
	path := os.Getenv("KYC_SANDBOX_IMAGE")
	if path == "" {
		t.Skip("KYC_SANDBOX_IMAGE not set")
	}
	img, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		t   domain.IDType
		num string
	}{{domain.IDTypeNIN, "70123456789"}, {domain.IDTypeBVN, "22222222222"}} {
		r, err := c.CheckSelfie(context.Background(), tc.t, tc.num, img)
		t.Logf("%s selfie: %+v, %v", tc.t, r, err)
		if err != nil {
			t.Errorf("%s selfie: %v", tc.t, err)
		}
	}
}
