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
	UnsplitSalary                                       bool // a salary no split has run on yet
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
		// Only for a salary not split yet: after a split, what's left stays
		// put unless the customer runs a split from Split Rules on purpose.
		CanRunSplit: f.Unallocated > 0 && f.ActiveRules > 0 && f.UnsplitSalary,
	}, nil
}

// MonthFlow is one Lagos month of the dashboard's cash-flow chart.
type MonthFlow struct {
	Month               string `json:"month"` // "2026-12"
	Label               string `json:"label"` // "Dec 26"
	ToWalletsKobo       int64  `json:"toWalletsKobo"`
	ToWallets           string `json:"toWallets"`
	ToBeneficiariesKobo int64  `json:"toBeneficiariesKobo"` // paid by the bank
	ToBeneficiaries     string `json:"toBeneficiaries"`
}

// CashFlow is the last n Lagos months (this one included), oldest first:
// what splits put in wallets and what the bank confirmed paying out to
// beneficiaries. It reads the same figures as the monthly summary email.
func (s *Service) CashFlow(ctx context.Context, userID uuid.UUID, n int) ([]MonthFlow, error) {
	if n < 1 || n > 12 {
		return nil, invalid("months", "Choose between 1 and 12 months")
	}
	thisMonth, _ := MonthOf(s.Now())
	out := make([]MonthFlow, 0, n)
	for i := n - 1; i >= 0; i-- {
		start := thisMonth.AddDate(0, -i, 0)
		f, err := s.Store.MonthlyFigures(ctx, userID, start, start.AddDate(0, 1, 0))
		if err != nil {
			return nil, err
		}
		out = append(out, MonthFlow{
			Month: start.Format("2006-01"), Label: start.Format("Jan 06"),
			ToWalletsKobo: f.ToWallets, ToWallets: money.FormatNaira(f.ToWallets),
			ToBeneficiariesKobo: f.ToBeneficiaries, ToBeneficiaries: money.FormatNaira(f.ToBeneficiaries),
		})
	}
	return out, nil
}
