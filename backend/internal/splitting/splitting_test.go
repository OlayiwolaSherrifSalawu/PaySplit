// Integration tests for split rules and split execution (FR-14 to FR-20).
package splitting_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/app"
)

type env struct {
	svc  *app.Service
	pool *pgxpool.Pool
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	return &env{pool: pool, svc: app.NewService(postgres.NewStore(pool), time.Now)}
}

func (e *env) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) user(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, email_verified_at) VALUES ('Ada','Obi',$1,'x',now()) RETURNING id`,
		dbtest.UniqueEmail(t)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) wallet(t *testing.T, user uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO wallets (user_id, name) VALUES ($1, $2) RETURNING id`, user, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := ledgerpg.EnsureAccount(context.Background(), e.pool, ledger.KindWallet, &id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) beneficiary(t *testing.T, user uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO beneficiaries (user_id, bank_code, bank_name, account_number, account_name) VALUES ($1,'044','Access Bank','1234567890','Ahamad Musa') RETURNING id`,
		user).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// salary credits the customer's salary account through the ledger and
// records a salary payment, as M3's webhook does. Returns the payment ID.
func (e *env) salary(t *testing.T, user uuid.UUID, kobo int64) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	acct, _ := ledgerpg.EnsureAccount(ctx, e.pool, ledger.KindSalary, &user)
	clearing, _ := ledgerpg.ProviderClearing(ctx, e.pool)
	ref := "TEST|" + uuid.NewString()
	entry, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "salary:test:" + ref, Kind: "salary_in",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -kobo}, {AccountID: acct, Amount: kobo}}})
	if err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
		VALUES ($1,'test',$2,$3,now(),$4) RETURNING id`, user, ref, kobo, entry).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) balance(t *testing.T, kind string, owner uuid.UUID) int64 {
	t.Helper()
	acct, err := ledgerpg.FindAccount(context.Background(), e.pool, kind, owner)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := ledgerpg.Balance(context.Background(), e.pool, acct)
	return b
}

func (e *env) rule(t *testing.T, user uuid.UUID, in app.RuleInput, activate bool) app.RuleView {
	t.Helper()
	r, err := e.svc.CreateRule(context.Background(), user, in)
	if err != nil {
		t.Fatal(err)
	}
	if activate {
		if r, err = e.svc.SetStatus(context.Background(), user, r.ID, "active"); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func field(err error, name string) bool {
	var ve app.ValidationError
	return errors.As(err, &ve) && ve.Fields[name] != ""
}

func TestCreateAndListRules(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	w := e.wallet(t, u, "Rent")
	b := e.beneficiary(t, u)
	ctx := context.Background()
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "beneficiary", DestinationID: b, AmountKind: "fixed", Amount: "20000", Priority: 2}, false)
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "percent", Percent: "12.5", Priority: 1}, false)
	rules, err := e.svc.ListRules(ctx, u)
	if err != nil || len(rules) != 2 {
		t.Fatalf("rules = %+v, %v", rules, err)
	}
	r := rules[0]
	if r.DestinationLabel != "Rent" || r.Percent != "12.5" || r.PercentBps != 1250 || r.Status != "draft" || r.Priority != 1 {
		t.Fatalf("first = %+v", r)
	}
	if rules[1].DestinationLabel != "Ahamad Musa · Access Bank" || rules[1].Amount != "20,000.00" {
		t.Fatalf("second = %+v", rules[1])
	}
}

func TestRuleValidation(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	w := e.wallet(t, u, "Rent")
	ctx := context.Background()
	cases := map[string]app.RuleInput{
		"amount":          {Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "fixed", Amount: "0", Priority: 1},
		"percent":         {Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "percent", Percent: "101", Priority: 1},
		"amountKind":      {Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "half", Priority: 1},
		"priority":        {Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "fixed", Amount: "10", Priority: 0},
		"destinationId":   {Name: "Rule", DestinationType: "wallet", DestinationID: e.wallet(t, e.user(t), "Theirs"), AmountKind: "fixed", Amount: "10", Priority: 1},
		"destinationType": {Name: "Rule", DestinationType: "bank", DestinationID: w, AmountKind: "fixed", Amount: "10", Priority: 1},
	}
	for name, in := range cases {
		if _, err := e.svc.CreateRule(ctx, u, in); !field(err, name) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestOneRulePerDestination(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	w := e.wallet(t, u, "Rent")
	in := app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "fixed", Amount: "10", Priority: 1}
	first := e.rule(t, u, in, false)
	if _, err := e.svc.CreateRule(context.Background(), u, in); !errors.Is(err, app.ErrRuleExists) {
		t.Fatalf("second rule: %v", err)
	}
	if err := e.svc.DeleteRule(context.Background(), u, first.ID); err != nil {
		t.Fatal(err)
	}
	e.rule(t, u, in, false) // allowed again once the first is deleted
}

func TestUpdatePauseAndOwnership(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	w := e.wallet(t, u, "Rent")
	ctx := context.Background()
	r := e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "fixed", Amount: "10", Priority: 1}, true)
	got, err := e.svc.UpdateRule(ctx, u, r.ID, app.RuleInput{Name: "Rule", AmountKind: "percent", Percent: "50", Priority: 3})
	if err != nil || got.PercentBps != 5000 || got.Priority != 3 || got.Status != "active" || got.DestinationLabel != "Rent" {
		t.Fatalf("updated = %+v, %v", got, err)
	}
	if got, err = e.svc.SetStatus(ctx, u, r.ID, "paused"); err != nil || got.Status != "paused" {
		t.Fatalf("paused = %+v, %v", got, err)
	}
	other := e.user(t)
	if _, err := e.svc.SetStatus(ctx, other, r.ID, "active"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
	if err := e.svc.DeleteRule(ctx, other, r.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user delete: %v", err)
	}
}

func TestActivateArchivedDestinationRefused(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	w := e.wallet(t, u, "Rent")
	r := e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: w, AmountKind: "fixed", Amount: "10", Priority: 1}, false)
	e.exec(t, `UPDATE wallets SET archived_at = now() WHERE id = $1`, w)
	if _, err := e.svc.SetStatus(context.Background(), u, r.ID, "active"); !errors.Is(err, app.ErrDestinationUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

// setup: salary ₦100,000, rules: Rent wallet 30% (p1), beneficiary ₦50,000
// (p2), Savings wallet ₦40,000 (p3, skipped: only ₦20,000 left), and a paused rule.
func (e *env) standard(t *testing.T) (u, rent, savings, ben uuid.UUID) {
	u = e.user(t)
	rent, savings, ben = e.wallet(t, u, "Rent"), e.wallet(t, u, "Savings"), e.beneficiary(t, u)
	paused := e.wallet(t, u, "Paused")
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: rent, AmountKind: "percent", Percent: "30", Priority: 1}, true)
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "beneficiary", DestinationID: ben, AmountKind: "fixed", Amount: "50000", Priority: 2}, true)
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: savings, AmountKind: "fixed", Amount: "40000", Priority: 3}, true)
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: paused, AmountKind: "fixed", Amount: "1", Priority: 4}, false)
	return
}

func autoPayload(user, payment uuid.UUID, kobo int64) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"userId": user.String(), "salaryPaymentId": payment.String(), "amountKobo": kobo})
	return b
}

func TestAutoSplit(t *testing.T) {
	e := newEnv(t)
	u, rent, savings, _ := e.standard(t)
	pay := e.salary(t, u, 10000000)
	if err := e.svc.HandleAutoSplit(context.Background(), autoPayload(u, pay, 10000000)); err != nil {
		t.Fatal(err)
	}
	if got := e.balance(t, ledger.KindWallet, rent); got != 3000000 {
		t.Fatalf("rent = %d", got)
	}
	if got := e.balance(t, ledger.KindWallet, savings); got != 0 {
		t.Fatalf("savings = %d (should be skipped)", got)
	}
	if got := e.balance(t, ledger.KindSalary, u); got != 2000000 {
		t.Fatalf("salary left = %d; want ₦20,000", got)
	}
	if n := e.count(t, `SELECT count(*) FROM transfers WHERE user_id = $1 AND status = 'pending' AND amount_kobo = 5000000`, u); n != 1 {
		t.Fatalf("pending transfers = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'payments.send_transfer' AND payload->>'transferId' IN (SELECT id::text FROM transfers WHERE user_id = $1)`, u); n != 1 {
		t.Fatalf("send jobs = %d", n)
	}
	hist, err := e.svc.History(context.Background(), u)
	if err != nil || len(hist) != 1 {
		t.Fatalf("history = %+v, %v", hist, err)
	}
	h := hist[0]
	if h.Trigger != "auto" || h.Status != "pending" || len(h.Lines) != 3 || h.Lines[2].Outcome != "skipped_insufficient_funds" ||
		h.Lines[1].TransferStatus != "pending" || h.Allocated != "80,000.00" {
		t.Fatalf("history = %+v", h)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.notify' AND payload->>'userId' = $1::text
		AND payload->>'key' = 'split_summary:' || (SELECT id::text FROM split_executions WHERE user_id = $1::uuid)
		AND payload->'email'->>'template' = 'split_summary' AND payload->>'body' = '₦80,000.00 was split across your rules.'`, u); n != 1 {
		t.Fatalf("summary notices = %d", n)
	}
}

// A split queued just before the customer closed their account finds it
// closed: nothing moves and nothing is sent (FR-25). The job is done, not
// retried.
func TestAutoSplitSkipsClosedAccount(t *testing.T) {
	e := newEnv(t)
	u, rent, _, _ := e.standard(t)
	pay := e.salary(t, u, 10000000)
	e.exec(t, `UPDATE users SET closed_at = now() WHERE id = $1`, u)
	if err := e.svc.HandleAutoSplit(context.Background(), autoPayload(u, pay, 10000000)); err != nil {
		t.Fatalf("auto split on a closed account: %v", err)
	}
	if got := e.balance(t, ledger.KindWallet, rent); got != 0 {
		t.Fatalf("rent = %d; a closed account must not be split", got)
	}
	if n := e.count(t, `SELECT count(*) FROM split_executions WHERE user_id = $1`, u); n != 0 {
		t.Fatalf("executions = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM transfers WHERE user_id = $1`, u); n != 0 {
		t.Fatalf("transfers = %d", n)
	}
}

func TestAutoSplitRunsOncePerSalary(t *testing.T) {
	e := newEnv(t)
	u, rent, _, _ := e.standard(t)
	pay := e.salary(t, u, 10000000)
	for range 2 {
		if err := e.svc.HandleAutoSplit(context.Background(), autoPayload(u, pay, 10000000)); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.balance(t, ledger.KindWallet, rent); got != 3000000 {
		t.Fatalf("rent = %d after a repeated job", got)
	}
	if n := e.count(t, `SELECT count(*) FROM split_executions WHERE salary_payment_id = $1`, pay); n != 1 {
		t.Fatalf("executions = %d", n)
	}
}

func TestPreviewMatchesRunNow(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := e.standard(t)
	e.salary(t, u, 10000000)
	ctx := context.Background()
	p, err := e.svc.Preview(ctx, u)
	if err != nil || p.AvailableKobo != 10000000 || len(p.Lines) != 3 {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	run, err := e.svc.RunNow(ctx, u, uuid.New())
	if err != nil || run.Trigger != "manual" {
		t.Fatalf("run = %+v, %v", run, err)
	}
	for i := range p.Lines {
		if p.Lines[i].Outcome != run.Lines[i].Outcome || p.Lines[i].AllocatedKobo != run.Lines[i].AllocatedKobo {
			t.Fatalf("line %d: preview %+v, run %+v", i, p.Lines[i], run.Lines[i])
		}
	}
	if _, err := e.svc.RunNow(ctx, e.user(t), uuid.New()); !errors.Is(err, app.ErrNothingToSplit) {
		t.Fatalf("empty salary: %v", err)
	}
}

// Run Now twice and the automatic split, all at once: the salary account
// lock means the money is allocated once, never more than the balance.
func TestConcurrentRunsNeverOverAllocate(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: rent, AmountKind: "fixed", Amount: "60000", Priority: 1}, true)
	pay := e.salary(t, u, 10000000)
	ctx := context.Background()
	var wg sync.WaitGroup
	wg.Go(func() { _, _ = e.svc.RunNow(ctx, u, uuid.New()) })
	wg.Go(func() { _, _ = e.svc.RunNow(ctx, u, uuid.New()) })
	wg.Go(func() { _ = e.svc.HandleAutoSplit(ctx, autoPayload(u, pay, 10000000)) })
	wg.Wait()
	if got := e.balance(t, ledger.KindWallet, rent); got != 6000000 {
		t.Fatalf("rent = %d; want exactly one ₦60,000 allocation", got)
	}
	if got := e.balance(t, ledger.KindSalary, u); got != 4000000 {
		t.Fatalf("salary = %d", got)
	}
}

func TestArchivedDestinationSkipped(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: rent, AmountKind: "fixed", Amount: "100", Priority: 1}, true)
	e.exec(t, `UPDATE wallets SET archived_at = now() WHERE id = $1`, rent)
	e.salary(t, u, 100000)
	run, err := e.svc.RunNow(context.Background(), u, uuid.New())
	if err != nil || run.Lines[0].Outcome != "skipped_destination_unavailable" || run.Status != "failed" {
		t.Fatalf("run = %+v, %v", run, err)
	}
	if got := e.balance(t, ledger.KindSalary, u); got != 100000 {
		t.Fatalf("salary = %d", got)
	}
}

// The kind payments enqueues must be the kind splitting handles.
func TestAutoSplitKindMatchesPayments(t *testing.T) {
	if app.KindAutoSplit != paymentsapp.KindAutoSplit {
		t.Fatalf("%q != %q", app.KindAutoSplit, paymentsapp.KindAutoSplit)
	}
	if app.KindSendTransfer != paymentsapp.KindSendTransfer {
		t.Fatalf("%q != %q", app.KindSendTransfer, paymentsapp.KindSendTransfer)
	}
}

// FR-14/FR-15: a rule has a name, and priority runs from 1 (first) to 10.
func TestRuleNameRequiredAndPriorityRange(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	w := e.wallet(t, u, "Rent")
	ctx := context.Background()
	in := app.RuleInput{DestinationType: "wallet", DestinationID: w, AmountKind: "fixed", Amount: "10", Priority: 1}
	if _, err := e.svc.CreateRule(ctx, u, in); !field(err, "name") {
		t.Fatalf("no name: %v", err)
	}
	in.Name, in.Priority = "  Rent  ", 11
	if _, err := e.svc.CreateRule(ctx, u, in); !field(err, "priority") {
		t.Fatalf("priority 11: %v", err)
	}
	in.Priority = 10
	r, err := e.svc.CreateRule(ctx, u, in)
	if err != nil || r.Name != "Rent" || r.Priority != 10 {
		t.Fatalf("created = %+v, %v", r, err)
	}
	in.Name = "House rent"
	if r, err = e.svc.UpdateRule(ctx, u, r.ID, in); err != nil || r.Name != "House rent" {
		t.Fatalf("renamed = %+v, %v", r, err)
	}
	got, err := e.svc.Rule(ctx, u, r.ID)
	if err != nil || got.Name != "House rent" || got.DestinationCategory != "other" {
		t.Fatalf("rule = %+v, %v", got, err)
	}
	if _, err := e.svc.Rule(ctx, e.user(t), r.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another user's rule: %v", err)
	}
}

// FR-19: a skipped rule shows what it needed and what was left at its turn.
func TestRuleHistoryShowsAvailableBefore(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	big := e.rule(t, u, app.RuleInput{Name: "Big", DestinationType: "wallet", DestinationID: e.wallet(t, u, "A"), AmountKind: "fixed", Amount: "60000", Priority: 1}, true)
	next := e.rule(t, u, app.RuleInput{Name: "Next", DestinationType: "wallet", DestinationID: e.wallet(t, u, "B"), AmountKind: "fixed", Amount: "50000", Priority: 2}, true)
	e.salary(t, u, 10000000)
	if _, err := e.svc.RunNow(ctx, u, uuid.New()); err != nil {
		t.Fatal(err)
	}
	runs, err := e.svc.RuleHistory(ctx, u, next.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	r := runs[0]
	if r.Outcome != "skipped_insufficient_funds" || r.AvailableBeforeKobo != 4000000 || r.RequestedKobo != 5000000 ||
		r.Reason != "Not enough left in salary" || r.EntryID != nil || r.Trigger != "manual" {
		t.Fatalf("skipped run = %+v", r)
	}
	first, _ := e.svc.RuleHistory(ctx, u, big.ID)
	if len(first) != 1 || first[0].AvailableBeforeKobo != 10000000 || first[0].EntryID == nil {
		t.Fatalf("allocated run = %+v", first)
	}
	if _, err := e.svc.RuleHistory(ctx, e.user(t), big.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another user's history: %v", err)
	}
}

// FR-18: Run Now retried with the same request ID returns the first run
// instead of splitting what is left a second time.
func TestRunNowSameRequestRunsOnce(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	e.rule(t, u, app.RuleInput{Name: "Rule", DestinationType: "wallet", DestinationID: rent, AmountKind: "percent", Percent: "30", Priority: 1}, true)
	e.salary(t, u, 10000000)
	ctx := context.Background()
	req := uuid.New()
	first, err := e.svc.RunNow(ctx, u, req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.RunNow(ctx, u, req)
	if err != nil || again.ID != first.ID || len(again.Lines) != 1 {
		t.Fatalf("retry = %+v, %v; want execution %s", again, err, first.ID)
	}
	if n := e.count(t, `SELECT count(*) FROM split_executions WHERE user_id = $1`, u); n != 1 {
		t.Fatalf("executions = %d", n)
	}
	if got := e.balance(t, ledger.KindWallet, rent); got != 3000000 {
		t.Fatalf("rent = %d; want one 30%% allocation", got)
	}
}

// FR-20: history shows each line's priority as it was when the split ran,
// the totals by destination kind, why a line was skipped, and the ledger
// entry behind each allocated line.
func TestHistoryBreakdown(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	first := e.rule(t, u, app.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: e.wallet(t, u, "Rent"), AmountKind: "fixed", Amount: "30000", Priority: 1}, true)
	e.rule(t, u, app.RuleInput{Name: "Mum", DestinationType: "beneficiary", DestinationID: e.beneficiary(t, u), AmountKind: "fixed", Amount: "10000", Priority: 2}, true)
	e.rule(t, u, app.RuleInput{Name: "Car", DestinationType: "wallet", DestinationID: e.wallet(t, u, "Car"), AmountKind: "fixed", Amount: "999999", Priority: 3}, true)
	e.salary(t, u, 10000000)
	if _, err := e.svc.RunNow(ctx, u, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateRule(ctx, u, first.ID, app.RuleInput{Name: "Rent", AmountKind: "fixed", Amount: "30000", Priority: 5}); err != nil {
		t.Fatal(err)
	}
	hist, err := e.svc.History(ctx, u)
	if err != nil || len(hist) != 1 || len(hist[0].Lines) != 3 {
		t.Fatalf("history = %+v, %v", hist, err)
	}
	h := hist[0]
	var priorities []int
	for _, l := range h.Lines {
		priorities = append(priorities, l.Priority)
	}
	if !slices.Equal(priorities, []int{1, 2, 3}) {
		t.Fatalf("priorities = %v; want the ones in force when it ran", priorities)
	}
	if h.WalletsKobo != 3000000 || h.BeneficiariesKobo != 1000000 || h.RemainingKobo != 6000000 ||
		h.Remaining != "60,000.00" || h.Base != "100,000.00" {
		t.Fatalf("totals = %+v", h)
	}
	if h.Lines[2].Reason != "Not enough left in salary" || h.Lines[2].EntryID != nil {
		t.Fatalf("skipped line = %+v", h.Lines[2])
	}
	if h.Lines[0].EntryID == nil || h.Lines[0].Reason != "" {
		t.Fatalf("allocated line = %+v", h.Lines[0])
	}
}

// A rule saved before M5 could have any priority up to 999 (the API now
// takes 1-10). It must keep running, and its line records that priority.
func TestOldRuleAbovePriorityTenStillSplits(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	r := e.rule(t, u, app.RuleInput{Name: "Old rule", DestinationType: "wallet", DestinationID: rent, AmountKind: "fixed", Amount: "1000", Priority: 1}, true)
	e.exec(t, `UPDATE split_rules SET priority = 50 WHERE id = $1`, r.ID)
	pay := e.salary(t, u, 500000)
	if err := e.svc.HandleAutoSplit(context.Background(), autoPayload(u, pay, 500000)); err != nil {
		t.Fatalf("split with a priority-50 rule: %v", err)
	}
	if got := e.balance(t, ledger.KindWallet, rent); got != 100000 {
		t.Fatalf("rent = %d; want ₦1,000", got)
	}
	if n := e.count(t, `SELECT count(*) FROM split_lines WHERE rule_id = $1 AND priority = 50`, r.ID); n != 1 {
		t.Fatalf("lines with priority 50 = %d", n)
	}
}

// FR-18: a salary is split once, whichever run gets to it first. Run Now
// after the automatic split must not pay the same rules again out of what's
// left, and an automatic job that runs after Run Now must not either.
func TestSalaryIsSplitOnceByAutoOrRunNow(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	u := e.user(t)
	ben := e.beneficiary(t, u)
	e.rule(t, u, app.RuleInput{Name: "Mum", DestinationType: "beneficiary", DestinationID: ben, AmountKind: "fixed", Amount: "10000", Priority: 1}, true)
	transfers := func() int { return e.count(t, `SELECT count(*) FROM transfers WHERE user_id = $1`, u) }

	first := e.salary(t, u, 10000000)
	if err := e.svc.HandleAutoSplit(ctx, autoPayload(u, first, 10000000)); err != nil {
		t.Fatal(err)
	}
	if p, err := e.svc.Preview(ctx, u); err != nil || p.AvailableKobo != 0 || p.AllocatedKobo != 0 {
		t.Fatalf("preview after the automatic split = %+v, %v; want nothing to split", p, err)
	}
	if _, err := e.svc.RunNow(ctx, u, uuid.New()); !errors.Is(err, app.ErrNothingToSplit) {
		t.Fatalf("Run Now after the automatic split: %v; want ErrNothingToSplit", err)
	}
	if n := transfers(); n != 1 {
		t.Fatalf("transfers = %d; Mum must be paid once", n)
	}

	// The next salary: Run Now gets there before the automatic job, and
	// splits that salary only, not the first one's leftover.
	second := e.salary(t, u, 5000000)
	if p, err := e.svc.Preview(ctx, u); err != nil || p.AvailableKobo != 5000000 {
		t.Fatalf("preview of the new salary = %+v, %v", p, err)
	}
	run, err := e.svc.RunNow(ctx, u, uuid.New())
	if err != nil || run.BaseKobo != 5000000 || run.AvailableKobo != 5000000 {
		t.Fatalf("run = %+v, %v; want only the new ₦50,000", run, err)
	}
	if err := e.svc.HandleAutoSplit(ctx, autoPayload(u, second, 5000000)); err != nil {
		t.Fatal(err)
	}
	if n := transfers(); n != 2 {
		t.Fatalf("transfers = %d; want one per salary", n)
	}
}

// A run that allocated nothing didn't split the salary: after fixing the
// rule, Run Now can still split it.
func TestRunThatAllocatedNothingCanBeRunAgain(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	r := e.rule(t, u, app.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: rent, AmountKind: "fixed", Amount: "999999", Priority: 1}, true)
	pay := e.salary(t, u, 10000000)
	if err := e.svc.HandleAutoSplit(ctx, autoPayload(u, pay, 10000000)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateRule(ctx, u, r.ID, app.RuleInput{Name: "Rent", AmountKind: "fixed", Amount: "30000", Priority: 1}); err != nil {
		t.Fatal(err)
	}
	if run, err := e.svc.RunNow(ctx, u, uuid.New()); err != nil || run.AllocatedKobo != 3000000 {
		t.Fatalf("run = %+v, %v", run, err)
	}
	if err := e.svc.HandleAutoSplit(ctx, autoPayload(u, pay, 10000000)); err != nil {
		t.Fatal(err)
	}
	if got := e.balance(t, ledger.KindWallet, rent); got != 3000000 {
		t.Fatalf("rent = %d", got)
	}
}

// FR-06: saved rules don't run while the customer must verify again; the
// salary waits, and Run Now can split it once they're approved.
func TestRulesWaitWhileReverificationRequired(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	e.rule(t, u, app.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: rent, AmountKind: "fixed", Amount: "100", Priority: 1}, true)
	e.exec(t, `INSERT INTO kyc_cases (user_id, status) VALUES ($1, 'reverification_required')`, u)
	pay := e.salary(t, u, 100000)
	if err := e.svc.HandleAutoSplit(ctx, autoPayload(u, pay, 100000)); err != nil {
		t.Fatal(err)
	}
	if got := e.balance(t, ledger.KindWallet, rent); got != 0 {
		t.Fatalf("rent = %d; nothing may move", got)
	}
	e.exec(t, `UPDATE kyc_cases SET status = 'approved' WHERE user_id = $1`, u)
	if run, err := e.svc.RunNow(ctx, u, uuid.New()); err != nil || run.AllocatedKobo != 10000 {
		t.Fatalf("after approval: %+v, %v", run, err)
	}
}

// FR-26: who changed a rule, and when, is in the audit log.
func TestRuleChangesAreAudited(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	u := e.user(t)
	r := e.rule(t, u, app.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: e.wallet(t, u, "Rent"), AmountKind: "fixed", Amount: "100", Priority: 1}, true)
	if _, err := e.svc.UpdateRule(ctx, u, r.ID, app.RuleInput{Name: "Rent", AmountKind: "fixed", Amount: "200", Priority: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetStatus(ctx, u, r.ID, "paused"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteRule(ctx, u, r.ID); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"rule.created", "rule.activated", "rule.updated", "rule.paused", "rule.deleted"} {
		if n := e.count(t, `SELECT count(*) FROM audit_events WHERE actor_user_id = $1 AND action = $2 AND target_id = $3`, u, action, r.ID.String()); n != 1 {
			t.Errorf("%s: %d audit rows; want 1", action, n)
		}
	}
	// A refused change leaves no row.
	if err := e.svc.DeleteRule(ctx, u, r.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE actor_user_id = $1 AND action = 'rule.deleted'`, u); n != 1 {
		t.Errorf("refused delete was audited: %d rows", n)
	}
}
