//go:build sandbox

// Contract test against the REAL Monnify sandbox. Opt-in only (never in CI):
//
//	cd backend && set -a && . ../.env && set +a && \
//	  go test -tags sandbox -run Sandbox -v ./internal/payments/adapters/monnify
//
// It checks that the real responses have the shapes our parsing expects.
package monnify_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

func TestSandboxContract(t *testing.T) {
	key, secret, contract := os.Getenv("MONNIFY_API_KEY"), os.Getenv("MONNIFY_SECRET_KEY"), os.Getenv("MONNIFY_CONTRACT_CODE")
	if key == "" || secret == "" || contract == "" {
		t.Skip("Monnify keys not set")
	}
	base := os.Getenv("MONNIFY_BASE_URL")
	if !strings.Contains(base, "sandbox") {
		t.Skip("refusing to run outside the sandbox")
	}
	c := monnify.New(base, key, secret, contract)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	banks, err := c.Banks(ctx)
	if err != nil || len(banks) < 10 || banks[0].Code == "" || banks[0].Name == "" {
		t.Fatalf("banks = %d, %v", len(banks), err)
	}
	if name, err := c.ResolveAccountName(ctx, "044", "1234567890"); err != nil || name == "" {
		t.Fatalf("resolve = %q, %v", name, err)
	}
	if _, err := c.ResolveAccountName(ctx, "058", "0123456789"); !errors.Is(err, app.ErrAccountNotFound) {
		t.Fatalf("resolve unknown = %v; want ErrAccountNotFound", err)
	}
	req := app.ReserveRequest{Reference: "paysplit-contract-" + uuid.NewString(), Name: "John Musa",
		Email: "contract@example.com", IDType: "nin", IDNumber: "70123456789"}
	first, err := c.ReserveAccount(ctx, req)
	if err != nil || first.AccountNumber == "" || first.BankName == "" {
		t.Fatalf("reserve = %+v, %v", first, err)
	}
	again, err := c.ReserveAccount(ctx, req) // the retry path: 422 then GET
	if err != nil || again.AccountNumber != first.AccountNumber {
		t.Fatalf("reserve again = %+v, %v; want %s", again, err, first.AccountNumber)
	}
	t.Logf("reserved at %s (%d banks listed)", first.BankName, len(banks))
}

// Payouts against the real sandbox: a new reference is accepted (pending
// while the sandbox wants an OTP), the same reference again returns that
// payout's status (the D05 path), and an unknown reference is not found.
func TestSandboxPayoutContract(t *testing.T) {
	key, secret, contract, wallet := os.Getenv("MONNIFY_API_KEY"), os.Getenv("MONNIFY_SECRET_KEY"), os.Getenv("MONNIFY_CONTRACT_CODE"), os.Getenv("MONNIFY_WALLET_ACCOUNT")
	if key == "" || secret == "" || contract == "" || wallet == "" {
		t.Skip("Monnify keys or wallet not set")
	}
	base := os.Getenv("MONNIFY_BASE_URL")
	if !strings.Contains(base, "sandbox") {
		t.Skip("refusing to run outside the sandbox")
	}
	c := monnify.New(base, key, secret, contract)
	c.WalletAccount = wallet
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p := app.Payout{Reference: "PS-contract-" + uuid.NewString()[:8], AmountKobo: 10000, BankCode: "044",
		AccountNumber: "1234567890", AccountName: "Ahamad Musa", Narration: "PaySplit contract test"}
	first, err := c.Disburse(ctx, p)
	if err != nil {
		t.Fatalf("disburse: %v", err)
	}
	again, err := c.Disburse(ctx, p)
	if err != nil || again.Status != first.Status {
		t.Fatalf("same reference: %+v, %v (first %+v)", again, err, first)
	}
	if st, err := c.PayoutStatus(ctx, p.Reference); err != nil || st.Status != first.Status || st.ProviderReference == "" {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if _, err := c.PayoutStatus(ctx, "PS-never-sent-"+uuid.NewString()[:8]); !errors.Is(err, app.ErrPayoutNotFound) {
		t.Fatalf("unknown reference: %v", err)
	}
	t.Logf("sandbox payout status: %s", first.Status)
}
