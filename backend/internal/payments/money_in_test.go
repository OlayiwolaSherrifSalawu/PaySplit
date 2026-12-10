// Integration tests for M3: salary account provisioning and money in.
package payments_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/sealed"
)

var sealKey = []byte("payments-test-seal-key-0123456789abcdef")

type moneyEnv struct {
	svc      *app.Service
	pool     *pgxpool.Pool
	provider *fakebank.Provider
	codec    monnify.Webhook
}

func newMoneyEnv(t *testing.T) *moneyEnv {
	t.Helper()
	pool := dbtest.Pool(t)
	e := &moneyEnv{pool: pool, provider: &fakebank.Provider{}, codec: monnify.Webhook{Secret: []byte("whsec-test")}}
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, domain.Lagos)
	e.svc = app.NewService(postgres.NewStore(pool), e.provider, e.codec, sealKey, func() time.Time { return now })
	return e
}

// customer inserts a user and returns its ID and email.
func (e *moneyEnv) customer(t *testing.T) (uuid.UUID, string) {
	t.Helper()
	var id uuid.UUID
	email := dbtest.UniqueEmail(t)
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, email_verified_at) VALUES ('John','Musa',$1,'x',now()) RETURNING id`,
		email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id, email
}

// admin is an administrator, the one who sends a simulated pay-in.
func (e *moneyEnv) admin(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, email_verified_at, role) VALUES ('Ad','Min',$1,'x',now(),'admin') RETURNING id`,
		dbtest.UniqueEmail(t)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *moneyEnv) provisionPayload(t *testing.T, id uuid.UUID, email string) json.RawMessage {
	t.Helper()
	s, err := sealed.Seal(sealKey, "70123456789")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(app.ProvisionAccountJob{UserID: id.String(), Name: "John Musa", Email: email, IDType: "nin", IDSealed: s})
	return b
}

// provisioned returns a customer who already has a salary account.
func (e *moneyEnv) provisioned(t *testing.T) uuid.UUID {
	t.Helper()
	id, email := e.customer(t)
	if err := e.svc.HandleProvisionJob(context.Background(), e.provisionPayload(t, id, email)); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *moneyEnv) webhook(t *testing.T, user uuid.UUID, ref string, kobo int64) []byte {
	t.Helper()
	body, _, err := e.codec.Build(app.PaymentEvent{AccountReference: user.String(), TransactionReference: ref, AmountKobo: kobo, PaidAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func (e *moneyEnv) deliver(t *testing.T, body []byte) (app.Outcome, error) {
	t.Helper()
	return e.svc.HandleWebhook(context.Background(), body, monnifySign(e.codec.Secret, body))
}

func (e *moneyEnv) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestProvisionCreatesAccountOnce(t *testing.T) {
	e := newMoneyEnv(t)
	id, email := e.customer(t)
	payload := e.provisionPayload(t, id, email)
	for range 2 { // at-least-once delivery: the job may run twice
		if err := e.svc.HandleProvisionJob(context.Background(), payload); err != nil {
			t.Fatal(err)
		}
	}
	if e.provider.Calls() != 1 {
		t.Fatalf("provider called %d times; want 1", e.provider.Calls())
	}
	if n := e.count(t, `SELECT count(*) FROM virtual_accounts WHERE user_id = $1`, id); n != 1 {
		t.Fatalf("virtual accounts = %d", n)
	}
	v, err := e.svc.SalaryAccount(context.Background(), id)
	if err != nil || v.Status != "ready" || v.AccountNumber == "" || v.BankName != "Wema bank" || v.BalanceKobo != 0 || v.Balance != "0.00" {
		t.Fatalf("view = %+v, %v", v, err)
	}
}

func TestProvisionOpensSealedID(t *testing.T) {
	e := newMoneyEnv(t)
	id, email := e.customer(t)
	if err := e.svc.HandleProvisionJob(context.Background(), e.provisionPayload(t, id, email)); err != nil {
		t.Fatal(err)
	}
	got := e.provider.Reserved[0]
	want := app.ReserveRequest{Reference: id.String(), Name: "John Musa", Email: email, IDType: "nin", IDNumber: "70123456789"}
	if got != want {
		t.Fatalf("reserve request = %+v\nwant %+v", got, want)
	}
}

// A job queued before M3 has no sealed ID: it must fail, not open an account
// without the ID the provider requires.
func TestProvisionWithoutSealedIDFails(t *testing.T) {
	e := newMoneyEnv(t)
	id, _ := e.customer(t)
	b, _ := json.Marshal(map[string]string{"userId": id.String()})
	if err := e.svc.HandleProvisionJob(context.Background(), b); err == nil {
		t.Fatal("provisioned without an ID")
	}
	if e.provider.Calls() != 0 {
		t.Fatal("provider was called")
	}
}

func TestProvisionProviderDownRetries(t *testing.T) {
	e := newMoneyEnv(t)
	id, email := e.customer(t)
	e.provider.Fail = app.ErrProviderUnavailable
	if err := e.svc.HandleProvisionJob(context.Background(), e.provisionPayload(t, id, email)); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if v, _ := e.svc.SalaryAccount(context.Background(), id); v.Status != "pending" {
		t.Fatalf("status = %q; want pending", v.Status)
	}
}

func TestWebhookCreditsOnce(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	body := e.webhook(t, id, "MNFY|"+uuid.NewString(), 50000050)
	out, err := e.deliver(t, body)
	if err != nil || out != app.OutcomeCredited {
		t.Fatalf("first = %q, %v", out, err)
	}
	out, err = e.deliver(t, body) // the provider retries
	if err != nil || out != app.OutcomeDuplicate {
		t.Fatalf("replay = %q, %v", out, err)
	}
	v, _ := e.svc.SalaryAccount(context.Background(), id)
	if v.BalanceKobo != 50000050 || v.Balance != "500,000.50" || len(v.RecentPayments) != 1 {
		t.Fatalf("view = %+v", v)
	}
	if n := e.count(t, `SELECT count(*) FROM salary_payments WHERE user_id = $1`, id); n != 1 {
		t.Fatalf("salary payments = %d", n)
	}
}

func TestConcurrentDuplicateWebhooksCreditOnce(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	body := e.webhook(t, id, "MNFY|"+uuid.NewString(), 100000)
	var wg sync.WaitGroup
	outs := make([]app.Outcome, 5)
	errs := make([]error, 5)
	for i := range 5 {
		wg.Go(func() { outs[i], errs[i] = e.deliver(t, body) })
	}
	wg.Wait()
	credited := 0
	for i := range 5 {
		if errs[i] != nil {
			t.Fatalf("delivery %d: %v", i, errs[i])
		}
		if outs[i] == app.OutcomeCredited {
			credited++
		}
	}
	if v, _ := e.svc.SalaryAccount(context.Background(), id); credited != 1 || v.BalanceKobo != 100000 {
		t.Fatalf("credited %d times, balance %d", credited, v.BalanceKobo)
	}
}

func TestUnknownAccountCreditsNobody(t *testing.T) {
	e := newMoneyEnv(t)
	ref := "MNFY|" + uuid.NewString()
	out, err := e.deliver(t, e.webhook(t, uuid.New(), ref, 100000))
	if err != nil || out != app.OutcomeUnknownAccount {
		t.Fatalf("out = %q, %v", out, err)
	}
	if n := e.count(t, `SELECT count(*) FROM journal_entries WHERE reference = $1`, "salary:monnify:"+ref); n != 0 {
		t.Fatal("an entry was posted for an unknown account")
	}
}

// A closed account takes no money (FR-25). The provider is acknowledged so
// it stops retrying, nothing is posted or split, and a person refunds it.
func TestClosedAccountCreditsNobody(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	e.exec(t, `UPDATE users SET closed_at = now() WHERE id = $1`, id)
	jobs := e.count(t, `SELECT count(*) FROM jobs WHERE payload->>'userId' = $1::text`, id)
	ref := "MNFY|" + uuid.NewString()
	out, err := e.deliver(t, e.webhook(t, id, ref, 100000))
	if err != nil || out != app.OutcomeClosedAccount {
		t.Fatalf("out = %q, %v", out, err)
	}
	if n := e.count(t, `SELECT count(*) FROM journal_entries WHERE reference = $1`, "salary:monnify:"+ref); n != 0 {
		t.Fatal("an entry was posted for a closed account")
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE payload->>'userId' = $1::text`, id); n != jobs {
		t.Fatalf("jobs queued for a closed account: %d", n-jobs)
	}
}

func TestBadSignatureRejected(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	body := e.webhook(t, id, "MNFY|"+uuid.NewString(), 100000)
	for _, sig := range []string{"", "00", monnifySign([]byte("attacker"), body)} {
		if _, err := e.svc.HandleWebhook(context.Background(), body, sig); !errors.Is(err, app.ErrBadSignature) {
			t.Fatalf("sig %q: err = %v", sig, err)
		}
	}
	if v, _ := e.svc.SalaryAccount(context.Background(), id); v.BalanceKobo != 0 {
		t.Fatalf("balance = %d after forged webhooks", v.BalanceKobo)
	}
}

func TestIgnoredEventAcknowledged(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	body := []byte(strings.Replace(string(e.webhook(t, id, "MNFY|x", 100)), "SUCCESSFUL_TRANSACTION", "SETTLEMENT_COMPLETION", 1))
	out, err := e.deliver(t, body)
	if err != nil || out != app.OutcomeIgnored {
		t.Fatalf("out = %q, %v", out, err)
	}
}

func TestPayInRequiresSalaryAccount(t *testing.T) {
	e := newMoneyEnv(t)
	id, _ := e.customer(t)
	if _, err := e.svc.PayIn(context.Background(), e.admin(t), id, "5000"); !errors.Is(err, app.ErrNoSalaryAccount) {
		t.Fatalf("err = %v", err)
	}
}

func TestPayInValidatesAmount(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	for _, amt := range []string{"", "0", "-5", "1.234", "abc", "10000000.01"} {
		var ve app.ValidationError
		if _, err := e.svc.PayIn(context.Background(), e.admin(t), id, amt); !errors.As(err, &ve) || ve.Fields["amount"] == "" {
			t.Errorf("PayIn(%q) err = %v; want ValidationError{amount}", amt, err)
		}
	}
}

func TestPayInCreditsThroughWebhookPath(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	res, err := e.svc.PayIn(context.Background(), e.admin(t), id, "250000.50")
	if err != nil || res.Outcome != app.OutcomeCredited || !strings.HasPrefix(res.Reference, "SIM-") {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if n := e.count(t, `SELECT count(*) FROM salary_payments WHERE user_id = $1 AND provider_reference = $2 AND amount_kobo = 25000050`, id, res.Reference); n != 1 {
		t.Fatal("pay-in not recorded as a salary payment")
	}
	if n := e.count(t, `SELECT count(*) FROM journal_entries WHERE reference = $1`, "salary:monnify:"+res.Reference); n != 1 {
		t.Fatal("pay-in not posted to the ledger")
	}
}

// FR-32: every pay-in is recorded with who sent it, to whom, how much, its
// reference and what happened, so the admin can follow its run.
func TestPayInIsRecorded(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	admin := e.admin(t)
	res, err := e.svc.PayIn(context.Background(), admin, id, "1500")
	if err != nil || res.ID == uuid.Nil || res.Outcome != app.OutcomeCredited {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if n := e.count(t, `SELECT count(*) FROM admin_pay_ins WHERE id = $1 AND admin_id = $2 AND user_id = $3 AND amount_kobo = 150000
		AND reference = $4 AND outcome = 'credited'`, res.ID, admin, id, res.Reference); n != 1 {
		t.Fatal("pay-in not recorded")
	}
}

func TestSalaryReceivedEmailQueued(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	res, err := e.svc.PayIn(context.Background(), e.admin(t), id, "1000")
	if err != nil {
		t.Fatal(err)
	}
	// One notify job (FR-24): the in-app notice, and the email inside it.
	var event, key, body, tmpl, amount, balance string
	if err := e.pool.QueryRow(context.Background(), `
		SELECT j.payload->>'event', j.payload->>'key', j.payload->>'body', j.payload->'email'->>'template',
		       j.payload->'email'->'data'->>'amount', j.payload->'email'->'data'->>'balance'
		FROM jobs j WHERE j.kind = 'notifications.notify' AND j.payload->>'userId' = $1::text`, id).Scan(&event, &key, &body, &tmpl, &amount, &balance); err != nil {
		t.Fatalf("salary notice: %v (pay-in %+v)", err, res)
	}
	var paymentID string
	if err := e.pool.QueryRow(context.Background(), `SELECT id::text FROM salary_payments WHERE user_id = $1`, id).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	if event != "salary_received" || key != "salary_received:"+paymentID || body != "₦1,000.00 arrived in your salary account." ||
		tmpl != "salary_received" || amount != "1,000.00" || balance != "1,000.00" {
		t.Fatalf("notice = %s %s %q %s %s %s", event, key, body, tmpl, amount, balance)
	}
}

// A recorded salary queues exactly one automatic split (FR-18), carrying
// the payment's ID so the split can run once per payment.
func TestAutoSplitQueuedWithPayment(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	if _, err := e.svc.PayIn(context.Background(), e.admin(t), id, "1000"); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs j JOIN salary_payments p ON p.id::text = j.payload->>'salaryPaymentId'
		WHERE j.kind = 'splitting.auto_split' AND p.user_id = $1 AND (j.payload->>'amountKobo')::bigint = 100000
		AND j.payload->>'userId' = $1::text`, id); n != 1 {
		t.Fatalf("auto split jobs = %d", n)
	}
}

func (e *moneyEnv) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

// FR-08, FR-21: salary is "awaited" once this cycle's expected date has
// passed (Lagos) with no salary payment since that date.
func TestSalaryAwaiting(t *testing.T) {
	e := newMoneyEnv(t)
	ctx := context.Background()
	user, _ := e.customer(t)
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, domain.Lagos) }
	e.svc.Now = func() time.Time { return at(7, 9) }
	v, err := e.svc.SetSalaryDay(ctx, user, 5)
	if err != nil || !v.Awaiting || v.AwaitingDate != "2026-12-05" {
		t.Fatalf("the 7th, nothing since the 5th: %+v, %v", v, err)
	}
	// A payment on the 6th arrived after the expected date: not awaited.
	acct, _ := ledgerpg.EnsureAccount(ctx, e.pool, ledger.KindSalary, &user)
	clearing, _ := ledgerpg.ProviderClearing(ctx, e.pool)
	ref := "TEST|" + uuid.NewString()
	entry, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "salary:test:" + ref, Kind: "salary_in",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -100000}, {AccountID: acct, Amount: 100000}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
		VALUES ($1, 'test', $2, 100000, $3, $4)`, user, ref, at(6, 10), entry); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.svc.GetSalarySchedule(ctx, user); v.Awaiting {
		t.Fatalf("paid on the 6th: %+v", v)
	}
	// On the 3rd, the 5th hasn't come yet.
	e.svc.Now = func() time.Time { return time.Date(2027, 1, 3, 9, 0, 0, 0, domain.Lagos) }
	if v, _ := e.svc.GetSalarySchedule(ctx, user); v.Awaiting {
		t.Fatalf("the 3rd: %+v", v)
	}
	// On the 5th itself it may still arrive later today.
	e.svc.Now = func() time.Time { return time.Date(2027, 1, 5, 23, 0, 0, 0, domain.Lagos) }
	if v, _ := e.svc.GetSalarySchedule(ctx, user); v.Awaiting {
		t.Fatalf("the 5th: %+v", v)
	}
	e.svc.Now = func() time.Time { return time.Date(2027, 1, 6, 0, 30, 0, 0, domain.Lagos) }
	if v, _ := e.svc.GetSalarySchedule(ctx, user); !v.Awaiting || v.AwaitingDate != "2027-01-05" {
		t.Fatalf("the 6th of January: %+v", v)
	}
}

// With real payouts on, a simulated pay-in would be unbacked money that the
// split could send out of the company's wallet as real transfers, so it is
// refused before anything is credited.
func TestPayInRefusedWhenPayoutsAreReal(t *testing.T) {
	e := newMoneyEnv(t)
	id := e.provisioned(t)
	e.svc.RealMoneyOut = true
	if _, err := e.svc.PayIn(context.Background(), e.admin(t), id, "5000"); !errors.Is(err, app.ErrPayInDisabled) {
		t.Fatalf("err = %v, want ErrPayInDisabled", err)
	}
	if n := e.count(t, `SELECT count(*) FROM salary_payments WHERE user_id = $1`, id); n != 0 {
		t.Fatalf("salary payments = %d, want none", n)
	}
}

// FR-07: when setting up the account has run out of tries the customer is
// told so, and can try again.
func TestProvisionFailedIsShownAndCanBeRetried(t *testing.T) {
	e := newMoneyEnv(t)
	ctx := context.Background()
	id, email := e.customer(t)
	status := func() string {
		v, err := e.svc.SalaryAccount(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return v.Status
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO jobs (kind, payload, status, attempts, last_error) VALUES ($1, $2, 'dead', 8, 'down')`,
		app.KindProvisionAccount, e.provisionPayload(t, id, email)); err != nil {
		t.Fatal(err)
	}
	if got := status(); got != "failed" {
		t.Fatalf("status = %q; want failed", got)
	}
	v, err := e.svc.RetryProvision(ctx, id)
	if err != nil || v.Status != "pending" {
		t.Fatalf("retry = %+v, %v", v, err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = $1 AND payload->>'userId' = $2 AND status = 'pending' AND attempts = 0`, app.KindProvisionAccount, id.String()); n != 1 {
		t.Fatalf("pending provision jobs = %d; want 1", n)
	}
	// Retrying when nothing failed changes nothing.
	if v, err := e.svc.RetryProvision(ctx, id); err != nil || v.Status != "pending" {
		t.Fatalf("second retry = %+v, %v", v, err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = $1 AND payload->>'userId' = $2`, app.KindProvisionAccount, id.String()); n != 1 {
		t.Fatalf("provision jobs = %d; want 1", n)
	}
}
