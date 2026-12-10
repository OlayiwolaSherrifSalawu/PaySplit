package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// AccountView is the customer's salary account for the dashboard. Amounts
// go out as integer kobo plus a formatted string, so the browser never does
// money arithmetic with floats.
type AccountView struct {
	Status         string        `json:"status"` // "pending" until the provider has made it, "failed" when it gave up
	BankName       string        `json:"bankName"`
	AccountNumber  string        `json:"accountNumber"`
	AccountName    string        `json:"accountName"`
	BalanceKobo    int64         `json:"balanceKobo"`
	Balance        string        `json:"balance"`
	RecentPayments []PaymentView `json:"recentPayments"`
}

type PaymentView struct {
	Reference  string `json:"reference"`
	AmountKobo int64  `json:"amountKobo"`
	Amount     string `json:"amount"`
	PaidAt     string `json:"paidAt"` // RFC 3339
}

func (s *Service) SalaryAccount(ctx context.Context, userID uuid.UUID) (AccountView, error) {
	v := AccountView{Status: "pending", Balance: money.FormatNaira(0), RecentPayments: []PaymentView{}}
	va, err := s.Store.VirtualAccount(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		failed, err := s.Store.ProvisionFailed(ctx, userID)
		if failed {
			v.Status = "failed"
		}
		return v, err
	}
	if err != nil {
		return AccountView{}, err
	}
	v.Status, v.BankName, v.AccountNumber, v.AccountName = "ready", va.BankName, va.AccountNumber, va.AccountName
	if v.BalanceKobo, err = s.Store.SalaryBalance(ctx, userID); err != nil {
		return AccountView{}, err
	}
	v.Balance = money.FormatNaira(v.BalanceKobo)
	payments, err := s.Store.RecentSalaryPayments(ctx, userID, 5)
	if err != nil {
		return AccountView{}, err
	}
	for _, p := range payments {
		v.RecentPayments = append(v.RecentPayments, PaymentView{Reference: p.Reference, AmountKobo: p.AmountKobo,
			Amount: money.FormatNaira(p.AmountKobo), PaidAt: p.PaidAt.UTC().Format("2006-01-02T15:04:05Z07:00")})
	}
	return v, nil
}

// RetryProvision tries again to create a salary account that failed (FR-07).
func (s *Service) RetryProvision(ctx context.Context, userID uuid.UUID) (AccountView, error) {
	if err := s.Store.RetryProvision(ctx, userID); err != nil {
		return AccountView{}, err
	}
	return s.SalaryAccount(ctx, userID)
}
