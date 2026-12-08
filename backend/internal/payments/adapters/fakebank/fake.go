// Package fakebank stands in for Monnify in development and tests when no
// Monnify keys are set. Production refuses to start without real keys.
package fakebank

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sync"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

// WebhookSecret signs development webhooks (it is not a secret: dev only).
const WebhookSecret = "development-only-webhook-secret"

// Provider records what it was asked, so tests can check it.
type Provider struct {
	mu       sync.Mutex
	Reserved []app.ReserveRequest
	Fail     error // when set, every call returns it
}

var _ app.AccountProvider = (*Provider)(nil)

// ReserveAccount returns the same account number for the same reference,
// like Monnify does.
func (p *Provider) ReserveAccount(_ context.Context, r app.ReserveRequest) (app.VirtualAccount, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Fail != nil {
		return app.VirtualAccount{}, p.Fail
	}
	p.Reserved = append(p.Reserved, r)
	sum := sha256.Sum256([]byte(r.Reference))
	n := (uint64(sum[0])<<24 | uint64(sum[1])<<16 | uint64(sum[2])<<8 | uint64(sum[3])) % 1_000_000_000
	return app.VirtualAccount{Provider: "monnify", Reference: r.Reference, BankName: "Wema bank", BankCode: "035",
		AccountNumber: fmt.Sprintf("9%09d", n), AccountName: r.Name}, nil
}

func (p *Provider) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.Reserved)
}

var banks = []app.Bank{{Code: "044", Name: "Access Bank"}, {Code: "058", Name: "GTBank"}, {Code: "035", Name: "Wema Bank"}}

func (p *Provider) Banks(context.Context) ([]app.Bank, error) {
	if p.Fail != nil {
		return nil, p.Fail
	}
	return banks, nil
}

// ResolveAccountName knows one demo account per bank: 1234567890.
func (p *Provider) ResolveAccountName(_ context.Context, bankCode, number string) (string, error) {
	if p.Fail != nil {
		return "", p.Fail
	}
	for _, b := range banks {
		if b.Code == bankCode && number == "1234567890" {
			return "Ahamad Musa", nil
		}
	}
	return "", app.ErrAccountNotFound
}
