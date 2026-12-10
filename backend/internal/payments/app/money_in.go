package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// Outcome says what a webhook delivery did. Every outcome is acknowledged
// to the provider (HTTP 200) so it stops retrying.
type Outcome string

const (
	OutcomeCredited       Outcome = "credited"
	OutcomeDuplicate      Outcome = "duplicate"       // already recorded: a retry
	OutcomeIgnored        Outcome = "ignored"         // not an event we act on
	OutcomeUnknownAccount Outcome = "unknown_account" // no such salary account
	OutcomeClosedAccount  Outcome = "closed_account"  // the customer closed their account: nothing credited
)

// MaxPayInKobo caps one simulated pay-in at ₦10,000,000.
const MaxPayInKobo = 10_000_000_00

var ErrNoSalaryAccount = errors.New("payments: customer has no salary account yet")

// ErrPayInDisabled: simulated pay-ins are off because payouts are real.
var ErrPayInDisabled = errors.New("payments: simulated pay-ins are off while payouts are real")

// KindNotify and its payload shape are the notifications context's
// contract (repeated here so payments doesn't import it; a test checks the
// kinds match). One notify job per event: notifications writes the in-app
// notice and sends the email the customer's preferences allow (FR-24).
const KindNotify = "notifications.notify"

// lagos is West Africa Time, for dates in receipts.
var lagos = time.FixedZone("WAT", 60*60)

// notify is the notify job payload.
func notify(userID uuid.UUID, event, key, title, body, to, toName string, data map[string]string) map[string]any {
	return map[string]any{"userId": userID, "event": event, "key": key, "title": title, "body": body,
		"email": map[string]any{"to": to, "toName": toName, "template": event, "data": data}}
}

// KindAutoSplit is the splitting context's job (repeated here, checked
// equal by a test); KindSendTransfer is ours, queued by splitting.
const (
	KindAutoSplit    = "splitting.auto_split"
	KindSendTransfer = "payments.send_transfer"
)

// HandleWebhook is the single entry point for incoming payments: the real
// webhook route and the admin's simulated pay-in both come through here.
// The signature is checked on the raw bytes before anything is parsed.
func (s *Service) HandleWebhook(ctx context.Context, body []byte, signature string) (Outcome, error) {
	if !s.Codec.Verify(body, signature) {
		return "", ErrBadSignature
	}
	ev, err := s.Codec.Parse(body)
	if errors.Is(err, ErrIgnoredEvent) {
		// Not a pay-in: maybe the outcome of one of our transfers.
		te, err := s.Codec.ParseTransfer(body)
		if errors.Is(err, ErrIgnoredEvent) {
			return OutcomeIgnored, nil
		}
		if err != nil {
			return "", err
		}
		return s.settleTransfer(ctx, te)
	}
	if err != nil {
		return "", err
	}
	return s.receive(ctx, ev)
}

// receive records one payment exactly once. The ledger entry's reference is
// derived from the provider's transaction reference, so a second delivery
// (even one running at the same moment) hits the unique index and becomes a
// no-op; the payment row and the email are only written after that.
func (s *Service) receive(ctx context.Context, ev PaymentEvent) (Outcome, error) {
	if ev.PaidAt.IsZero() {
		ev.PaidAt = s.Now()
	}
	outcome := OutcomeCredited
	err := s.Store.InTx(ctx, func(tx Tx) error {
		_, cust, err := tx.VirtualAccountByRef(ctx, ev.AccountReference)
		if errors.Is(err, ErrNotFound) {
			outcome = OutcomeUnknownAccount
			return nil
		}
		if err != nil {
			return err
		}
		// Under the salary account's lock, as closing is: either the close
		// committed first and we see it here, or it waits for this credit
		// and then sees the money and refuses.
		salary, err := tx.LockSalary(ctx, cust.UserID)
		if err != nil {
			return err
		}
		closed, err := tx.UserClosed(ctx, cust.UserID)
		if err != nil {
			return err
		}
		if closed {
			outcome = OutcomeClosedAccount
			return nil
		}
		clearing, err := tx.ClearingAccountID(ctx)
		if err != nil {
			return err
		}
		entry, err := tx.Post(ctx, ledger.Entry{
			Reference: "salary:" + ev.Provider + ":" + ev.TransactionReference,
			Kind:      "salary_in",
			Memo:      "Salary received",
			Postings: []ledger.Posting{
				{AccountID: clearing, Amount: -ev.AmountKobo},
				{AccountID: salary, Amount: ev.AmountKobo},
			},
		})
		if errors.Is(err, ErrDuplicateEntry) {
			outcome = OutcomeDuplicate
			return nil
		}
		if err != nil {
			return err
		}
		paymentID, err := tx.InsertSalaryPayment(ctx, SalaryPayment{UserID: cust.UserID, Provider: ev.Provider,
			Reference: ev.TransactionReference, AmountKobo: ev.AmountKobo, PaidAt: ev.PaidAt, EntryID: entry})
		if err != nil {
			return err
		}
		// The automatic split (FR-18) is queued with the payment, so a
		// recorded salary is always split and a rolled-back one never is.
		if err := tx.Enqueue(ctx, KindAutoSplit, map[string]any{
			"userId": cust.UserID, "salaryPaymentId": paymentID, "amountKobo": ev.AmountKobo}); err != nil {
			return err
		}
		balance, err := tx.SalaryBalance(ctx, cust.UserID)
		if err != nil {
			return err
		}
		// Queued in the same transaction (outbox): no notice for a payment
		// that rolled back, and no recorded payment without its notice.
		amount := money.FormatNaira(ev.AmountKobo)
		return tx.Enqueue(ctx, KindNotify, notify(cust.UserID, "salary_received", "salary_received:"+paymentID.String(),
			"Salary received", "₦"+amount+" arrived in your salary account.", cust.Email, cust.FirstName,
			map[string]string{"firstName": cust.FirstName, "amount": amount, "balance": money.FormatNaira(balance)}))
	})
	if err != nil {
		return "", err
	}
	return outcome, nil
}

// PayInResult is what the admin sees after a simulated pay-in. ID is the
// recorded run, which the admin then follows (FR-32).
type PayInResult struct {
	ID        uuid.UUID `json:"id"`
	Outcome   Outcome   `json:"outcome"`
	Reference string    `json:"reference"`
}

// PayIn simulates an employer paying salary into the customer's account
// (FR-32). The sandbox has no API to trigger a real transfer, so we build
// the provider's webhook, sign it with the provider secret, and hand it to
// HandleWebhook: the same checks and the same recording as real money.
// The caller (the admin route) checks KYC eligibility first. The run is
// then recorded with the admin who sent it; that row is the pay-in's audit
// record.
func (s *Service) PayIn(ctx context.Context, adminID, userID uuid.UUID, amount string) (PayInResult, error) {
	if s.RealMoneyOut {
		return PayInResult{}, ErrPayInDisabled
	}
	kobo, err := money.ParseNaira(amount)
	if err != nil {
		return PayInResult{}, ValidationError{Fields: map[string]string{"amount": "Enter an amount like 250000 or 250000.50"}}
	}
	if kobo > MaxPayInKobo {
		return PayInResult{}, ValidationError{Fields: map[string]string{"amount": "A single pay-in can be at most ₦10,000,000"}}
	}
	va, err := s.Store.VirtualAccount(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return PayInResult{}, ErrNoSalaryAccount
	}
	if err != nil {
		return PayInResult{}, err
	}
	ref := "SIM-" + uuid.NewString()
	body, sig, err := s.Codec.Build(PaymentEvent{AccountReference: va.Reference, TransactionReference: ref, AmountKobo: kobo, PaidAt: s.Now()})
	if err != nil {
		return PayInResult{}, err
	}
	out, err := s.HandleWebhook(ctx, body, sig)
	if err != nil {
		return PayInResult{}, err
	}
	// The salary is already recorded; if this insert fails the admin gets an
	// error, and the payment still shows in the salary payments list.
	id, err := s.Store.RecordPayIn(ctx, adminID, userID, kobo, ref, out)
	if err != nil {
		return PayInResult{}, err
	}
	return PayInResult{ID: id, Outcome: out, Reference: ref}, nil
}
