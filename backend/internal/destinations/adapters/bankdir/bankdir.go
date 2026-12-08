// Package bankdir adapts the payments provider (Monnify or the fake bank)
// to the destinations context's BankDirectory port, translating its types
// and errors so destinations/app never imports payments.
package bankdir

import (
	"context"
	"errors"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/app"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

// Provider is what both monnify.Client and fakebank.Provider offer.
type Provider interface {
	Banks(ctx context.Context) ([]paymentsapp.Bank, error)
	ResolveAccountName(ctx context.Context, bankCode, number string) (string, error)
}

type Directory struct{ p Provider }

var _ app.BankDirectory = Directory{}

func New(p Provider) Directory { return Directory{p: p} }

func (d Directory) Banks(ctx context.Context) ([]app.Bank, error) {
	banks, err := d.p.Banks(ctx)
	if err != nil {
		return nil, errors.Join(app.ErrProviderUnavailable, err)
	}
	out := make([]app.Bank, len(banks))
	for i, b := range banks {
		out[i] = app.Bank{Code: b.Code, Name: b.Name}
	}
	return out, nil
}

func (d Directory) ResolveAccountName(ctx context.Context, bankCode, number string) (string, error) {
	name, err := d.p.ResolveAccountName(ctx, bankCode, number)
	switch {
	case errors.Is(err, paymentsapp.ErrAccountNotFound):
		return "", app.ErrAccountNotFound
	case err != nil:
		return "", errors.Join(app.ErrProviderUnavailable, err)
	}
	return name, nil
}
