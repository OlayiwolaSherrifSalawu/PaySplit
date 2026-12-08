package app

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// MonthRecipient is a customer who gets a monthly summary (FR-24).
type MonthRecipient struct {
	UserID           uuid.UUID
	FirstName, Email string
}

// MonthFigures is one customer's month, in kobo.
type MonthFigures struct {
	SalaryReceived, ToWallets, ToBeneficiaries int64
	Skipped, Runs                              int
}

// ActiveCustomers are the open customer accounts with a salary payment or
// a split run in [from, to). Notifications sends them a summary.
func (s *Service) ActiveCustomers(ctx context.Context, from, to time.Time) ([]MonthRecipient, error) {
	return s.Store.MonthlyCustomers(ctx, from, to)
}

// MonthlyFigures is what the monthly summary says: salary in, put in
// wallets, paid to beneficiaries (confirmed by the bank), rules skipped,
// runs.
func (s *Service) MonthlyFigures(ctx context.Context, userID uuid.UUID, from, to time.Time) (MonthFigures, error) {
	return s.Store.MonthlyFigures(ctx, userID, from, to)
}
