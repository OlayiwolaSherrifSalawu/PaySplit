package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// Figures are the dashboard's raw numbers for one customer and month.
type Figures struct {
	SalaryReceived, Allocated, WalletTotal, Unallocated int64
	ActiveRules                                         int
}

type DashboardView struct {
	Month              string `json:"month"` // "December 2026"
	SalaryReceivedKobo int64  `json:"salaryReceivedKobo"`
	SalaryReceived     string `json:"salaryReceived"`
	AllocatedKobo      int64  `json:"allocatedKobo"` // this month: wallet allocations + paid transfers
	Allocated          string `json:"allocated"`
	WalletTotalKobo    int64  `json:"walletTotalKobo"`
	WalletTotal        string `json:"walletTotal"`
	UnallocatedKobo    int64  `json:"unallocatedKobo"` // salary account balance
	Unallocated        string `json:"unallocated"`
	ActiveRules        int    `json:"activeRules"`
	CanRunSplit        bool   `json:"canRunSplit"`
}

// MonthOf is [first instant of t's Lagos month, first instant of the next).
func MonthOf(t time.Time) (time.Time, time.Time) {
	l := t.In(Lagos)
	start := time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, Lagos)
	return start, start.AddDate(0, 1, 0)
}

// Dashboard is this month's figures (FR-21). A transfer counts as
// allocated once the bank has paid it, not while it's still pending.
func (s *Service) Dashboard(ctx context.Context, userID uuid.UUID) (DashboardView, error) {
	start, end := MonthOf(s.Now())
	f, err := s.Store.Dashboard(ctx, userID, start, end)
	if err != nil {
		return DashboardView{}, err
	}
	return DashboardView{
		Month:              start.Format("January 2006"),
		SalaryReceivedKobo: f.SalaryReceived, SalaryReceived: money.FormatNaira(f.SalaryReceived),
		AllocatedKobo: f.Allocated, Allocated: money.FormatNaira(f.Allocated),
		WalletTotalKobo: f.WalletTotal, WalletTotal: money.FormatNaira(f.WalletTotal),
		UnallocatedKobo: f.Unallocated, Unallocated: money.FormatNaira(f.Unallocated),
		ActiveRules: f.ActiveRules,
		CanRunSplit: f.Unallocated > 0 && f.ActiveRules > 0,
	}, nil
}
