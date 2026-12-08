package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// KindMonthlySummaries is the job that sends last month's summaries, then
// books itself for the next month.
const KindMonthlySummaries = "notifications.monthly_summaries"

// lagos is West Africa Time: months begin and end at midnight there.
var lagos = time.FixedZone("WAT", 60*60)

// Recipient is a customer to send a summary to.
type Recipient struct {
	UserID           uuid.UUID
	FirstName, Email string
}

// MonthFigures is one customer's month, in kobo.
type MonthFigures struct {
	SalaryReceived, ToWallets, ToBeneficiaries int64
	Skipped, Runs                              int
}

// MonthlySource is the port reporting implements (wired in main), so
// notifications reads no money tables itself.
type MonthlySource interface {
	// ActiveCustomers had a salary payment or a split run in [from, to).
	ActiveCustomers(ctx context.Context, from, to time.Time) ([]Recipient, error)
	MonthlyFigures(ctx context.Context, userID uuid.UUID, from, to time.Time) (MonthFigures, error)
}

// NextMonthlyRun is the 1st of the month after now, at 08:00 Lagos.
func NextMonthlyRun(now time.Time) time.Time {
	n := now.In(lagos)
	return time.Date(n.Year(), n.Month()+1, 1, 8, 0, 0, 0, lagos)
}

// HandleMonthlySummaries sends each active customer a summary of the
// previous Lagos month (FR-24), then books next month's run. Each summary's
// key is the customer and the month, so a retried run sends none twice.
func (s *Service) HandleMonthlySummaries(ctx context.Context, _ json.RawMessage) error {
	now := s.Now().In(lagos)
	to := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, lagos)
	from := to.AddDate(0, -1, 0)
	if s.Monthly != nil {
		who, err := s.Monthly.ActiveCustomers(ctx, from, to)
		if err != nil {
			return err
		}
		for _, r := range who {
			f, err := s.Monthly.MonthlyFigures(ctx, r.UserID, from, to)
			if err != nil {
				return err
			}
			if err := s.notify(ctx, monthlyJob(r, f, from)); err != nil {
				return err
			}
		}
	}
	return s.Store.EnsureMonthlyJob(ctx, s.Now())
}

func monthlyJob(r Recipient, f MonthFigures, month time.Time) NotifyJob {
	name := month.Format("January 2006")
	salary := money.FormatNaira(f.SalaryReceived)
	return NotifyJob{
		UserID: r.UserID, Event: EventMonthlySummary,
		Key:   fmt.Sprintf("monthly_summary:%s:%s", r.UserID, month.Format("2006-01")),
		Title: "Your " + month.Format("January") + " summary",
		Body:  fmt.Sprintf("₦%s salary, ₦%s to wallets, ₦%s sent.", salary, money.FormatNaira(f.ToWallets), money.FormatNaira(f.ToBeneficiaries)),
		Email: EmailJob{To: r.Email, ToName: r.FirstName, Template: "monthly_summary", Data: map[string]string{
			"firstName": r.FirstName, "month": name, "salary": salary, "wallets": money.FormatNaira(f.ToWallets),
			"beneficiaries": money.FormatNaira(f.ToBeneficiaries), "skipped": fmt.Sprint(f.Skipped), "runs": fmt.Sprint(f.Runs)}},
	}
}
