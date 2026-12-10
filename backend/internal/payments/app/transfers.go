package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

const (
	KindCheckTransfer = "payments.check_transfer"
	// DefaultNarration is what the recipient's bank statement shows when the
	// customer didn't set one for the beneficiary.
	DefaultNarration = "PaySplit salary split"

	OutcomeTransferUpdated Outcome = "transfer_updated"
	OutcomeUnknownTransfer Outcome = "unknown_transfer" // not one of ours
	OutcomeAmountMismatch  Outcome = "amount_mismatch"  // ignored and logged: never trusted
	// OutcomeStatusConflict: the provider contradicts a finished transfer
	// (SUCCESS after FAILED, or FAILED after SUCCESS). Nothing moves; a
	// person checks the provider's dashboard.
	OutcomeStatusConflict Outcome = "status_conflict"

	firstCheck = 30 * time.Second
	maxCheck   = time.Hour
	giveUp     = 24 * time.Hour
)

// TransferJob is the payload of send_transfer and check_transfer.
type TransferJob struct {
	TransferID uuid.UUID `json:"transferId"`
	Attempt    int       `json:"attempt,omitempty"`
	// SendGaveUp marks the check queued when the send job ran out of
	// retries: no send is in flight any more, so "the provider never got
	// it" is final and the transfer can be failed and refunded.
	SendGaveUp bool `json:"sendGaveUp,omitempty"`
}

// SendGaveUpCheck turns a dead send_transfer job's payload into the
// check_transfer payload that follows it up (queued by the worker's
// OnDead hook in the same transaction that kills the send).
func SendGaveUpCheck(sendPayload json.RawMessage) (json.RawMessage, error) {
	job, err := decodeTransferJob(sendPayload)
	if err != nil {
		return nil, err
	}
	return json.Marshal(TransferJob{TransferID: job.TransferID, Attempt: 1, SendGaveUp: true})
}

// reasonNeverSent is what the customer reads when the bank couldn't be
// reached at all.
const reasonNeverSent = "The bank couldn't be reached, so the transfer wasn't sent"

// checkDelay: 30 s, then doubling, at most an hour.
func checkDelay(attempt int) time.Duration {
	d := firstCheck
	for i := 1; i < attempt && d < maxCheck; i++ {
		d *= 2
	}
	return min(d, maxCheck)
}

func decodeTransferJob(payload json.RawMessage) (TransferJob, error) {
	var job TransferJob
	if err := json.Unmarshal(payload, &job); err != nil || job.TransferID == uuid.Nil {
		return job, fmt.Errorf("payments: decode transfer job: %v", err)
	}
	return job, nil
}

// HandleSendTransfer sends one pending transfer. A network error or
// timeout returns the error so the queue retries; the retry sends the same
// reference, the provider refuses it as a duplicate and we get its status.
func (s *Service) HandleSendTransfer(ctx context.Context, payload json.RawMessage) error {
	job, err := decodeTransferJob(payload)
	if err != nil {
		return err
	}
	t, err := s.Store.Transfer(ctx, job.TransferID)
	if err != nil {
		return err
	}
	if t.Status != PayoutPending {
		return nil // already settled
	}
	narration := t.Narration
	if narration == "" {
		narration = DefaultNarration
	}
	if err := s.Store.RecordAttempt(ctx, t.ID, s.Now()); err != nil {
		return err
	}
	res, err := s.Payouts.Disburse(ctx, Payout{Reference: t.Reference, AmountKobo: t.AmountKobo, BankCode: t.BankCode,
		AccountNumber: t.AccountNumber, AccountName: t.AccountName, Narration: narration})
	if err != nil {
		// Best effort: the attempt is already counted, and the summary is
		// only for people reading the history.
		_ = s.Store.RecordAttemptError(ctx, t.ID, AttemptSummary(err))
	}
	var rejected PayoutRejected
	if errors.As(err, &rejected) {
		_, err = s.settleTransfer(ctx, TransferEvent{Reference: t.Reference, Status: PayoutFailed, Reason: rejected.Reason})
		return err
	}
	if err != nil {
		return err
	}
	if res.Status.final() {
		_, err = s.settleTransfer(ctx, TransferEvent{Reference: t.Reference, ProviderReference: res.ProviderReference,
			Status: res.Status, Reason: res.Reason})
		return err
	}
	if s.SimulatePayouts {
		return s.simulateOutcome(ctx, t)
	}
	return s.scheduleCheck(ctx, t.ID, 1)
}

// HandleCheckTransfer is reconciliation: it asks the provider for the
// status, in case a webhook was lost, and checks again later while the
// transfer is pending, for up to a day.
func (s *Service) HandleCheckTransfer(ctx context.Context, payload json.RawMessage) error {
	job, err := decodeTransferJob(payload)
	if err != nil {
		return err
	}
	t, err := s.Store.Transfer(ctx, job.TransferID)
	if err != nil {
		return err
	}
	if t.Status != PayoutPending {
		return nil
	}
	res, err := s.Payouts.PayoutStatus(ctx, t.Reference)
	switch {
	case errors.Is(err, ErrPayoutNotFound) && job.SendGaveUp:
		// The send gave up and the provider never got it: fail it, which
		// returns the money to the salary account.
		_, err = s.settleTransfer(ctx, TransferEvent{Reference: t.Reference, Status: PayoutFailed, Reason: reasonNeverSent})
		return err
	case errors.Is(err, ErrPayoutNotFound): // the send is still being retried
	case err != nil:
		return err
	case res.Status.final():
		_, err = s.settleTransfer(ctx, TransferEvent{Reference: t.Reference, ProviderReference: res.ProviderReference,
			Status: res.Status, Reason: res.Reason})
		return err
	}
	if s.Now().Sub(t.CreatedAt) >= giveUp {
		return nil // stays pending: a person has to look (a known limit)
	}
	return s.Store.InTx(ctx, func(tx Tx) error {
		next := TransferJob{TransferID: t.ID, Attempt: max(job.Attempt, 1) + 1, SendGaveUp: job.SendGaveUp}
		return tx.EnqueueAt(ctx, KindCheckTransfer, next, s.Now().Add(checkDelay(next.Attempt)))
	})
}

func (s *Service) scheduleCheck(ctx context.Context, id uuid.UUID, attempt int) error {
	return s.Store.InTx(ctx, func(tx Tx) error {
		return tx.EnqueueAt(ctx, KindCheckTransfer, TransferJob{TransferID: id, Attempt: attempt}, s.Now().Add(checkDelay(attempt)))
	})
}

// simulateOutcome stands in for the provider's webhook when payouts are
// simulated (the sandbox needs an OTP for every transfer). It builds and
// signs a disbursement event and runs it through HandleWebhook, the same
// path a real one takes. An amount ending in 13 kobo simulates a failure.
func (s *Service) simulateOutcome(ctx context.Context, t Transfer) error {
	ev := TransferEvent{Reference: t.Reference, ProviderReference: "SIM-" + t.Reference, AmountKobo: t.AmountKobo, Status: PayoutSuccess}
	if t.AmountKobo%100 == 13 {
		ev.Status, ev.Reason = PayoutFailed, "Simulated failure"
	}
	body, sig, err := s.Codec.BuildTransfer(ev)
	if err != nil {
		return err
	}
	_, err = s.HandleWebhook(ctx, body, sig)
	return err
}

// settleTransfer applies a transfer's outcome exactly once. Under the
// transfer row lock, status only moves forward:
//
//	pending → success   in_flight −x, external_payouts +x
//	pending → failed    in_flight −x, salary +x (money back)
//	success → reversed  external_payouts −x, salary +x (money back)
//
// A replay changes nothing. A contradiction (FAILED after SUCCESS, or
// SUCCESS after FAILED) changes nothing either, and is flagged for a person.
func (s *Service) settleTransfer(ctx context.Context, ev TransferEvent) (Outcome, error) {
	outcome := OutcomeTransferUpdated
	err := s.Store.InTx(ctx, func(tx Tx) error {
		t, err := tx.LockTransfer(ctx, ev.Reference)
		if errors.Is(err, ErrNotFound) {
			outcome = OutcomeUnknownTransfer
			return nil
		}
		if err != nil {
			return err
		}
		if ev.AmountKobo != 0 && ev.AmountKobo != t.AmountKobo {
			outcome = OutcomeAmountMismatch
			return nil
		}
		to := ev.Status
		if t.Status == PayoutPending && to == PayoutReversed {
			to = PayoutFailed // never paid out, so it's a failure
		}
		var from, into, step string
		switch {
		case t.Status == PayoutPending && to == PayoutSuccess:
			from, into, step = ledger.KindTransfersInFlight, ledger.KindExternalPayouts, "paid"
		case t.Status == PayoutPending && to == PayoutFailed:
			from, into, step = ledger.KindTransfersInFlight, ledger.KindSalary, "failed"
		case t.Status == PayoutSuccess && to == PayoutReversed:
			from, into, step = ledger.KindExternalPayouts, ledger.KindSalary, "reversed"
		case t.Status == to:
			outcome = OutcomeDuplicate
			return nil
		default:
			outcome = OutcomeStatusConflict
			return nil
		}
		fromID, err := tx.LedgerAccountID(ctx, from, t.UserID)
		if err != nil {
			return err
		}
		intoID, err := tx.LedgerAccountID(ctx, into, t.UserID)
		if err != nil {
			return err
		}
		if _, err := tx.Post(ctx, ledger.Entry{Reference: "transfer-" + step + ":" + t.ID.String(), Kind: "transfer_" + step,
			Memo:     "Transfer to " + t.AccountName + " " + step,
			Postings: []ledger.Posting{{AccountID: fromID, Amount: -t.AmountKobo}, {AccountID: intoID, Amount: t.AmountKobo}}}); err != nil {
			return err
		}
		if err := tx.SetTransferStatus(ctx, t.ID, to, ev.Reason, ev.ProviderReference); err != nil {
			return err
		}
		// The customer hears either way (FR-24), in this transaction.
		amount := money.FormatNaira(t.AmountKobo)
		if into != ledger.KindSalary {
			return tx.Enqueue(ctx, KindNotify, notify(t.UserID, "transfer_receipt", "transfer_receipt:"+t.ID.String(),
				"Transfer sent", "₦"+amount+" reached "+t.AccountName+".", t.Email, t.FirstName,
				map[string]string{"firstName": t.FirstName, "amount": amount, "recipient": t.AccountName, "bank": t.BankName,
					"reference": t.Reference, "date": s.Now().In(lagos).Format("2 Jan 2006, 15:04")}))
		}
		return tx.Enqueue(ctx, KindNotify, notify(t.UserID, "transfer_failed", "transfer_failed:"+t.ID.String(),
			"Transfer failed", "₦"+amount+" to "+t.AccountName+" didn't go through. The money is back in your salary account.",
			t.Email, t.FirstName, map[string]string{"firstName": t.FirstName, "amount": amount,
				"recipient": t.AccountName + " · " + t.BankName}))
	})
	if err != nil {
		return "", err
	}
	return outcome, nil
}

// AttemptSummary says why a send failed in words safe to store and show:
// never a raw response body, a URL or a key.
func AttemptSummary(err error) string {
	var rejected PayoutRejected
	var status ProviderStatusError
	switch {
	case errors.As(err, &rejected):
		reason := []rune(rejected.Reason)
		if len(reason) > 120 {
			reason = reason[:120]
		}
		return "Rejected: " + string(reason)
	case errors.Is(err, ErrProviderTimeout), errors.Is(err, context.DeadlineExceeded):
		return "Provider timed out"
	case errors.As(err, &status):
		return fmt.Sprintf("Provider error %d", status.Code)
	}
	return "Provider unavailable"
}
