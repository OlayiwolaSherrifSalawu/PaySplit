// Integration tests for money out: sending a transfer, its outcome from a
// webhook or a status check, and every way a late or repeated message could
// move money twice.
package payments_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

type transferEnv struct {
	*moneyEnv
	payouts *fakebank.Payouts
}

func newTransferEnv(t *testing.T) *transferEnv {
	e := &transferEnv{moneyEnv: newMoneyEnv(t), payouts: &fakebank.Payouts{}}
	e.svc.Payouts = e.payouts
	e.svc.Now = time.Now // check jobs are compared with the database clock
	return e
}

// transfer gives a customer ₦salary, holds kobo of it in flight and creates
// the pending transfer, as a split does. Returns the user, transfer ID and
// our reference.
func (e *transferEnv) transfer(t *testing.T, salary, kobo int64) (uuid.UUID, uuid.UUID, string) {
	t.Helper()
	ctx := context.Background()
	user, _ := e.customer(t)
	acct, _ := ledgerpg.EnsureAccount(ctx, e.pool, ledger.KindSalary, &user)
	clearing, _ := ledgerpg.ProviderClearing(ctx, e.pool)
	inFlight, _ := ledgerpg.SystemAccount(ctx, e.pool, ledger.KindTransfersInFlight)
	id := uuid.New()
	ref := "PS-" + uuid.NewString()[:8]
	if _, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "salary:test:" + ref, Kind: "salary_in",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -salary}, {AccountID: acct, Amount: salary}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "transfer-out:" + id.String(), Kind: "transfer_out",
		Postings: []ledger.Posting{{AccountID: acct, Amount: -kobo}, {AccountID: inFlight, Amount: kobo}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO transfers (id, user_id, reference, amount_kobo, bank_code, bank_name, account_number, account_name)
		VALUES ($1, $2, $3, $4, '044', 'Access Bank', '1234567890', 'Ahamad Musa')`, id, user, ref, kobo); err != nil {
		t.Fatal(err)
	}
	return user, id, ref
}

func sendPayload(id uuid.UUID) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"transferId": id.String()})
	return b
}

func (e *transferEnv) status(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM transfers WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *transferEnv) salaryOf(t *testing.T, user uuid.UUID) int64 {
	t.Helper()
	acct, _ := ledgerpg.FindAccount(context.Background(), e.pool, ledger.KindSalary, user)
	b, _ := ledgerpg.Balance(context.Background(), e.pool, acct)
	return b
}

func (e *transferEnv) entries(t *testing.T, id uuid.UUID) int {
	return e.count(t, `SELECT count(*) FROM journal_entries WHERE reference LIKE 'transfer-%' AND reference LIKE '%' || $1::text`, id)
}

// event delivers a signed disbursement webhook.
func (e *transferEnv) event(t *testing.T, ref string, kobo int64, status app.PayoutStatus) app.Outcome {
	t.Helper()
	body, sig, err := e.codec.BuildTransfer(app.TransferEvent{Reference: ref, ProviderReference: "MFDS-" + ref, AmountKobo: kobo, Status: status})
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.svc.HandleWebhook(context.Background(), body, sig)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSendTransferSuccessSettlesOnce(t *testing.T) {
	e := newTransferEnv(t)
	e.payouts.Outcome = app.PayoutSuccess
	user, id, ref := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if s := e.status(t, id); s != "success" {
		t.Fatalf("status = %s", s)
	}
	if out := e.event(t, ref, 40000, app.PayoutSuccess); out != app.OutcomeDuplicate {
		t.Fatalf("replayed success = %s", out)
	}
	if n := e.entries(t, id); n != 2 { // out + paid, nothing more
		t.Fatalf("entries = %d", n)
	}
	if got := e.salaryOf(t, user); got != 60000 {
		t.Fatalf("salary = %d", got)
	}
}

func TestPendingTransferQueuesCheckThenFailureReturnsMoney(t *testing.T) {
	e := newTransferEnv(t)
	user, id, ref := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'payments.check_transfer' AND payload->>'transferId' = $1::text AND run_at > now()`, id); n != 1 {
		t.Fatalf("check jobs = %d", n)
	}
	if out := e.event(t, ref, 40000, app.PayoutFailed); out != app.OutcomeTransferUpdated {
		t.Fatalf("failed event = %s", out)
	}
	if s := e.status(t, id); s != "failed" {
		t.Fatalf("status = %s", s)
	}
	if got := e.salaryOf(t, user); got != 100000 {
		t.Fatalf("salary = %d; the failed transfer's money should be back", got)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.notify' AND payload->>'key' = 'transfer_failed:' || $2::text
		AND payload->>'userId' = $1::text AND payload->'email'->>'template' = 'transfer_failed'
		AND payload->>'body' = '₦400.00 to Ahamad Musa didn''t go through. The money is back in your salary account.'`, user, id); n != 1 {
		t.Fatalf("failure notices = %d", n)
	}
}

// FR-24: a transfer that lands gets a receipt, once, however often the
// provider tells us.
func TestTransferSuccessQueuesReceipt(t *testing.T) {
	e := newTransferEnv(t)
	user, id, ref := e.transfer(t, 100000, 40000)
	for range 2 {
		e.event(t, ref, 40000, app.PayoutSuccess)
	}
	var n int
	var body, tmpl, recipient, bank, reference string
	if err := e.pool.QueryRow(context.Background(), `
		SELECT count(*) OVER (), payload->>'body', payload->'email'->>'template', payload->'email'->'data'->>'recipient',
		       payload->'email'->'data'->>'bank', payload->'email'->'data'->>'reference'
		FROM jobs WHERE kind = 'notifications.notify' AND payload->>'key' = 'transfer_receipt:' || $1::text`, id).Scan(&n, &body, &tmpl, &recipient, &bank, &reference); err != nil {
		t.Fatal(err)
	}
	if n != 1 || body != "₦400.00 reached Ahamad Musa." || tmpl != "transfer_receipt" || recipient != "Ahamad Musa" || bank != "Access Bank" || reference != ref {
		t.Fatalf("receipt jobs = %d: %q %s %s %s %s", n, body, tmpl, recipient, bank, reference)
	}
	if k := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.notify' AND payload->>'userId' = $1::text AND payload->>'event' = 'transfer_failed'`, user); k != 0 {
		t.Fatalf("failure notices on success = %d", k)
	}
}

func TestSuccessThenReversedReturnsMoney(t *testing.T) {
	e := newTransferEnv(t)
	user, id, ref := e.transfer(t, 100000, 40000)
	e.event(t, ref, 40000, app.PayoutSuccess)
	if out := e.event(t, ref, 40000, app.PayoutReversed); out != app.OutcomeTransferUpdated {
		t.Fatalf("reversed = %s", out)
	}
	if s := e.status(t, id); s != "reversed" || e.salaryOf(t, user) != 100000 {
		t.Fatalf("status = %s, salary = %d", s, e.salaryOf(t, user))
	}
}

func TestLateFailureAfterSuccessIgnored(t *testing.T) {
	e := newTransferEnv(t)
	user, id, ref := e.transfer(t, 100000, 40000)
	e.event(t, ref, 40000, app.PayoutSuccess)
	if out := e.event(t, ref, 40000, app.PayoutFailed); out != app.OutcomeStatusConflict {
		t.Fatalf("late failure = %s", out)
	}
	if s := e.status(t, id); s != "success" || e.salaryOf(t, user) != 60000 {
		t.Fatalf("status = %s, salary = %d", s, e.salaryOf(t, user))
	}
}

// Money already went back to the customer, then the provider says it was
// paid after all. Nothing moves twice; a person has to look.
func TestLateSuccessAfterFailureNeedsAttention(t *testing.T) {
	e := newTransferEnv(t)
	user, id, ref := e.transfer(t, 100000, 40000)
	e.event(t, ref, 40000, app.PayoutFailed)
	if out := e.event(t, ref, 40000, app.PayoutSuccess); out != app.OutcomeStatusConflict {
		t.Fatalf("late success = %s", out)
	}
	if s := e.status(t, id); s != "failed" || e.salaryOf(t, user) != 100000 {
		t.Fatalf("status = %s, salary = %d", s, e.salaryOf(t, user))
	}
	if out := e.event(t, ref, 40000, app.PayoutFailed); out != app.OutcomeDuplicate {
		t.Fatalf("replayed failure = %s", out)
	}
}

func TestTransferAmountMismatchIgnored(t *testing.T) {
	e := newTransferEnv(t)
	_, id, ref := e.transfer(t, 100000, 40000)
	if out := e.event(t, ref, 40001, app.PayoutSuccess); out != app.OutcomeAmountMismatch {
		t.Fatalf("mismatch = %s", out)
	}
	if s := e.status(t, id); s != "pending" {
		t.Fatalf("status = %s", s)
	}
}

func TestUnknownTransferAcknowledged(t *testing.T) {
	e := newTransferEnv(t)
	if out := e.event(t, "PS-nobody", 100, app.PayoutSuccess); out != app.OutcomeUnknownTransfer {
		t.Fatalf("unknown = %s", out)
	}
}

// The provider accepted the payout but our request timed out. The retry
// sends the same reference, the provider refuses it as a duplicate, and
// we read the status instead: one payout, never two.
func TestSendTimeoutThenRetryPaysOnce(t *testing.T) {
	e := newTransferEnv(t)
	e.payouts.Outcome = app.PayoutSuccess
	e.payouts.FailAfterAccept = 1
	_, id, _ := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("first send: %v", err)
	}
	if s := e.status(t, id); s != "pending" {
		t.Fatalf("status after timeout = %s", s)
	}
	if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if e.payouts.Sent() != 1 || e.status(t, id) != "success" {
		t.Fatalf("payouts = %d, status = %s", e.payouts.Sent(), e.status(t, id))
	}
}

func TestRejectedPayoutFailsAndReturnsMoney(t *testing.T) {
	e := newTransferEnv(t)
	e.payouts.Reject = "Invalid destination account"
	user, id, _ := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if s := e.status(t, id); s != "failed" || e.salaryOf(t, user) != 100000 {
		t.Fatalf("status = %s, salary = %d", s, e.salaryOf(t, user))
	}
}

func TestCheckTransferSettlesFromStatus(t *testing.T) {
	e := newTransferEnv(t)
	_, id, ref := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	e.payouts.SetStatus(ref, app.PayoutSuccess)
	if err := e.svc.HandleCheckTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if s := e.status(t, id); s != "success" {
		t.Fatalf("status = %s", s)
	}
}

// PAYOUTS_SIMULATED: the outcome arrives as a signed webhook through the
// real path. An amount ending in 13 kobo simulates a failed transfer.
func TestSimulatedPayouts(t *testing.T) {
	e := newTransferEnv(t)
	e.svc.SimulatePayouts = true
	_, ok, _ := e.transfer(t, 100000, 40000)
	user, bad, _ := e.transfer(t, 100000, 40013)
	for _, id := range []uuid.UUID{ok, bad} {
		if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); err != nil {
			t.Fatal(err)
		}
	}
	if e.status(t, ok) != "success" || e.status(t, bad) != "failed" || e.salaryOf(t, user) != 100000 {
		t.Fatalf("ok = %s, bad = %s, salary = %d", e.status(t, ok), e.status(t, bad), e.salaryOf(t, user))
	}
}

// Still pending at the provider: check again later, with a longer wait.
func TestCheckStillPendingReschedules(t *testing.T) {
	e := newTransferEnv(t)
	_, id, _ := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleSendTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.HandleCheckTransfer(context.Background(), json.RawMessage(`{"transferId":"`+id.String()+`","attempt":1}`)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'payments.check_transfer' AND payload->>'transferId' = $1::text
		AND payload->>'attempt' = '2' AND run_at > now() + interval '50 seconds'`, id); n != 1 {
		t.Fatalf("second check jobs = %d", n)
	}
}

// The beneficiary's narration (FR-12) travels with the transfer to the bank.
func TestTransferUsesNarration(t *testing.T) {
	e := newTransferEnv(t)
	ctx := context.Background()
	_, id, _ := e.transfer(t, 100000, 40000)
	e.exec(t, `UPDATE transfers SET narration = 'Monthly upkeep' WHERE id = $1`, id)
	if err := e.svc.HandleSendTransfer(ctx, sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if got := e.payouts.Last().Narration; got != "Monthly upkeep" {
		t.Fatalf("narration = %q", got)
	}
	_, id2, _ := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleSendTransfer(ctx, sendPayload(id2)); err != nil {
		t.Fatal(err)
	}
	if got := e.payouts.Last().Narration; got != "PaySplit salary split" {
		t.Fatalf("default narration = %q", got)
	}
}

// FR-28: every send attempt is counted before the provider is called, so a
// crash mid-call still counts, and a failure leaves a safe summary.
func TestSendAttemptsRecorded(t *testing.T) {
	e := newTransferEnv(t)
	e.payouts.Outcome = app.PayoutSuccess
	e.payouts.FailAfterAccept = 1 // the provider takes the payout, then we time out
	_, id, _ := e.transfer(t, 100000, 40000)
	ctx := context.Background()
	if err := e.svc.HandleSendTransfer(ctx, sendPayload(id)); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("first send: %v", err)
	}
	if err := e.svc.HandleSendTransfer(ctx, sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	var attempts int
	var lastErr string
	var at *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT attempts, last_error, last_attempt_at FROM transfers WHERE id = $1`, id).Scan(&attempts, &lastErr, &at); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || lastErr != "Provider timed out" || at == nil || e.status(t, id) != "success" {
		t.Fatalf("attempts = %d, last error = %q, at = %v, status = %s", attempts, lastErr, at, e.status(t, id))
	}
}

func TestAttemptErrorSummaries(t *testing.T) {
	long := strings.Repeat("x", 200)
	for err, want := range map[error]string{
		app.ErrProviderTimeout:                   "Provider timed out",
		app.ProviderStatusError{Code: 503}:       "Provider error 503",
		app.PayoutRejected{Reason: "Bad acct"}:   "Rejected: Bad acct",
		app.PayoutRejected{Reason: long}:         "Rejected: " + long[:120],
		errors.New("dial tcp: secret=sk_live_x"): "Provider unavailable",
	} {
		if got := app.AttemptSummary(err); got != want {
			t.Errorf("%v → %q; want %q", err, got, want)
		}
	}
}

// The send job ran out of retries (the provider was down) and the provider
// never got the transfer: the follow-up check fails it, so the money comes
// back instead of sitting in flight forever.
func TestSendGaveUpAndProviderNeverGotItReturnsMoney(t *testing.T) {
	e := newTransferEnv(t)
	user, id, _ := e.transfer(t, 100000, 40000)
	payload, err := app.SendGaveUpCheck(sendPayload(id))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.HandleCheckTransfer(context.Background(), payload); err != nil {
		t.Fatal(err)
	}
	if s := e.status(t, id); s != "failed" {
		t.Fatalf("status = %s, want failed", s)
	}
	if got := e.salaryOf(t, user); got != 100000 {
		t.Fatalf("salary = %d, want the 40000 back", got)
	}
}

// An ordinary check that finds nothing at the provider keeps waiting: the
// send may still be retrying.
func TestCheckNotFoundWhileSendRetriesWaits(t *testing.T) {
	e := newTransferEnv(t)
	_, id, _ := e.transfer(t, 100000, 40000)
	if err := e.svc.HandleCheckTransfer(context.Background(), sendPayload(id)); err != nil {
		t.Fatal(err)
	}
	if s := e.status(t, id); s != "pending" {
		t.Fatalf("status = %s, want pending", s)
	}
}
