// Integration tests for the reporting read model (FR-21 to FR-23). The data
// is made by the real services (split, transfer webhooks, withdraw), so the
// tests prove the read model matches what the money code writes.
package reporting_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	destbankdir "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/bankdir"
	destpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/postgres"
	destapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identitypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	identityapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	identitydomain "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	paypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres"
	payapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/pdf"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
	splitpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/adapters/postgres"
	splitapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/app"
)

type env struct {
	pool    *pgxpool.Pool
	svc     *app.Service
	split   *splitapp.Service
	pay     *payapp.Service
	dest    *destapp.Service
	codec   monnify.Webhook
	payouts *fakebank.Payouts
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	e := &env{pool: pool, codec: monnify.Webhook{Secret: []byte("whsec-test")}, payouts: &fakebank.Payouts{}}
	e.svc = app.NewService(postgres.NewStore(pool), time.Now)
	e.split = splitapp.NewService(splitpg.NewStore(pool), time.Now)
	e.pay = payapp.NewService(paypg.NewStore(pool), &fakebank.Provider{}, e.codec, []byte("reporting-test-seal-key-0123456789abc"), time.Now)
	e.pay.Payouts = e.payouts
	e.dest = destapp.NewService(destpg.NewStore(pool), destbankdir.New(&fakebank.Provider{}), time.Now)
	return e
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
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO wallets (user_id, name, category) VALUES ($1, $2, 'rent') RETURNING id`, user, name).Scan(&id); err != nil {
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

// salary credits the salary account and records the payment, as the
// money-in webhook does.
func (e *env) salary(t *testing.T, user uuid.UUID, kobo int64) {
	t.Helper()
	ctx := context.Background()
	acct, _ := ledgerpg.EnsureAccount(ctx, e.pool, ledger.KindSalary, &user)
	clearing, _ := ledgerpg.ProviderClearing(ctx, e.pool)
	ref := "MNFY|" + uuid.NewString()
	entry, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "salary:test:" + ref, Kind: "salary_in",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -kobo}, {AccountID: acct, Amount: kobo}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
		VALUES ($1,'test',$2,$3,now(),$4)`, user, ref, kobo, entry); err != nil {
		t.Fatal(err)
	}
}

func (e *env) rule(t *testing.T, user uuid.UUID, in splitapp.RuleInput) {
	t.Helper()
	r, err := e.split.CreateRule(context.Background(), user, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.split.SetStatus(context.Background(), user, r.ID, "active"); err != nil {
		t.Fatal(err)
	}
}

type scene struct {
	user, rent, ben, transfer uuid.UUID
	ref                       string // our PS- transfer reference
}

// scenario: salary ₦100,000, then Run Now pays the Rent wallet ₦30,000 and
// the beneficiary ₦10,000. The transfer is sent and stays pending.
func (e *env) scenario(t *testing.T) scene {
	t.Helper()
	ctx := context.Background()
	s := scene{user: e.user(t)}
	s.rent = e.wallet(t, s.user, "Rent")
	s.ben = e.beneficiary(t, s.user)
	e.salary(t, s.user, 10000000)
	e.rule(t, s.user, splitapp.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: s.rent, AmountKind: "fixed", Amount: "30000", Priority: 1})
	e.rule(t, s.user, splitapp.RuleInput{Name: "Mum", DestinationType: "beneficiary", DestinationID: s.ben, AmountKind: "fixed", Amount: "10000", Priority: 2})
	if _, err := e.split.RunNow(ctx, s.user, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT id, reference FROM transfers WHERE user_id = $1`, s.user).Scan(&s.transfer, &s.ref); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{"transferId": s.transfer.String()})
	if err := e.pay.HandleSendTransfer(ctx, payload); err != nil {
		t.Fatal(err)
	}
	return s
}

// event delivers a signed disbursement webhook for the transfer.
func (e *env) event(t *testing.T, s scene, status payapp.PayoutStatus) {
	t.Helper()
	body, sig, err := e.codec.BuildTransfer(payapp.TransferEvent{Reference: s.ref, ProviderReference: "MFDS-" + s.ref, AmountKobo: 1000000, Status: status})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pay.HandleWebhook(context.Background(), body, sig); err != nil {
		t.Fatal(err)
	}
}

func (e *env) list(t *testing.T, user uuid.UUID, f app.TxFilter) []app.TxView {
	t.Helper()
	if f.Limit == 0 {
		f.Limit = 100
	}
	page, err := e.svc.Transactions(context.Background(), user, f)
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

func byType(items []app.TxView, typ string) []app.TxView {
	var out []app.TxView
	for _, v := range items {
		if v.Type == typ {
			out = append(out, v)
		}
	}
	return out
}

func types(items []app.TxView) []string {
	out := make([]string, len(items))
	for i, v := range items {
		out[i] = v.Type
	}
	return out
}

func TestTransactionTypesAndDirections(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	if _, err := e.dest.Withdraw(context.Background(), s.user, s.rent, uuid.New(), "5000"); err != nil {
		t.Fatal(err)
	}
	items := e.list(t, s.user, app.TxFilter{})
	got := types(items)
	if len(got) != 4 || got[0] != app.TypeWithdrawal || got[3] != app.TypeSalary {
		t.Fatalf("types = %v", got)
	}
	// The split's two entries share a timestamp: compare them as a set.
	middle := []string{got[1], got[2]}
	slices.Sort(middle)
	if middle[0] != app.TypeTransfer || middle[1] != app.TypeWalletAllocation {
		t.Fatalf("split entries = %v", middle)
	}
	want := map[string]struct {
		dir    string
		amount int64
	}{
		app.TypeWithdrawal:       {"internal", 500000},
		app.TypeTransfer:         {"out", 1000000},
		app.TypeWalletAllocation: {"internal", 3000000},
		app.TypeSalary:           {"in", 10000000},
	}
	for _, v := range items {
		w := want[v.Type]
		if v.Direction != w.dir || v.AmountKobo != w.amount {
			t.Errorf("%s: direction %s amount %d; want %s %d", v.Type, v.Direction, v.AmountKobo, w.dir, w.amount)
		}
	}
	alloc := byType(items, app.TypeWalletAllocation)[0]
	if alloc.Source != "Salary account" || alloc.Destination != "Wallet: Rent" || alloc.Description != "To Rent" {
		t.Errorf("allocation = %+v", alloc)
	}
	tr := byType(items, app.TypeTransfer)[0]
	if tr.Destination != "Ahamad Musa · Access Bank · ****7890" || tr.Reference != s.ref || tr.Status != app.StatusPending {
		t.Errorf("transfer = %+v", tr)
	}
	if wd := byType(items, app.TypeWithdrawal)[0]; wd.Source != "Wallet: Rent" || wd.Destination != "Salary account" {
		t.Errorf("withdrawal = %+v", wd)
	}
}

func TestTransferLifecycleInList(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	before := e.list(t, s.user, app.TxFilter{})
	tr := byType(before, app.TypeTransfer)[0]
	if tr.Status != app.StatusPending {
		t.Fatalf("status = %s", tr.Status)
	}
	e.event(t, s, payapp.PayoutSuccess)
	after := e.list(t, s.user, app.TxFilter{})
	if got := byType(after, app.TypeTransfer)[0]; got.ID != tr.ID || got.Status != app.StatusSuccessful {
		t.Fatalf("after success = %+v", got)
	}
	if len(after) != len(before) {
		t.Fatalf("paying out added rows: %d → %d", len(before), len(after))
	}
	e.event(t, s, payapp.PayoutReversed)
	final := e.list(t, s.user, app.TxFilter{})
	if got := byType(final, app.TypeTransfer)[0]; got.Status != app.StatusReversed {
		t.Fatalf("after reversal = %+v", got)
	}
	rev := byType(final, app.TypeReversal)
	if len(final) != len(before)+1 || len(rev) != 1 || rev[0].Direction != "in" || rev[0].AmountKobo != 1000000 {
		t.Fatalf("rows %d → %d, reversal = %+v", len(before), len(final), rev)
	}
}

func TestFailedTransferShowsRefund(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	e.event(t, s, payapp.PayoutFailed)
	items := e.list(t, s.user, app.TxFilter{})
	tr := byType(items, app.TypeTransfer)[0]
	refund := byType(items, app.TypeRefund)
	if tr.Status != app.StatusFailed || len(refund) != 1 || refund[0].Direction != "in" {
		t.Fatalf("transfer = %+v, refund = %+v", tr, refund)
	}
	d, err := e.svc.Transaction(context.Background(), s.user, tr.ID)
	if err != nil || d.NextStep == "" || d.ReceiptAvailable {
		t.Fatalf("detail = %+v, %v", d, err)
	}
}

func TestTransactionFilters(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	if _, err := e.dest.Withdraw(context.Background(), s.user, s.rent, uuid.New(), "5000"); err != nil {
		t.Fatal(err)
	}
	t.Run("type", func(t *testing.T) {
		if got := e.list(t, s.user, app.TxFilter{Type: app.TypeTransfer}); len(got) != 1 {
			t.Fatalf("got %v", types(got))
		}
	})
	t.Run("status", func(t *testing.T) {
		got := e.list(t, s.user, app.TxFilter{Status: app.StatusPending})
		if len(got) == 0 {
			t.Fatal("no pending rows")
		}
		for _, v := range got {
			if v.Status != app.StatusPending {
				t.Fatalf("got %+v", v)
			}
		}
	})
	t.Run("wallet", func(t *testing.T) {
		got := types(e.list(t, s.user, app.TxFilter{WalletID: &s.rent}))
		slices.Sort(got)
		if !slices.Equal(got, []string{app.TypeWalletAllocation, app.TypeWithdrawal}) {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("all wallets", func(t *testing.T) {
		got := slices.Compact(slices.Sorted(slices.Values(types(e.list(t, s.user, app.TxFilter{WalletsOnly: true})))))
		if !slices.Equal(got, []string{app.TypeWalletAllocation, app.TypeWithdrawal}) {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("beneficiary", func(t *testing.T) {
		if got := types(e.list(t, s.user, app.TxFilter{BeneficiaryID: &s.ben})); !slices.Equal(got, []string{app.TypeTransfer}) {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("dates", func(t *testing.T) {
		from, to := time.Now().Add(time.Hour), time.Now().Add(2*time.Hour)
		if got := e.list(t, s.user, app.TxFilter{From: &from, To: &to}); len(got) != 0 {
			t.Fatalf("got %v", types(got))
		}
	})
	t.Run("reference", func(t *testing.T) {
		if got := e.list(t, s.user, app.TxFilter{Query: s.ref}); len(got) != 1 || got[0].Type != app.TypeTransfer {
			t.Fatalf("got %v", types(got))
		}
	})
	t.Run("description any case", func(t *testing.T) {
		got := e.list(t, s.user, app.TxFilter{Query: "rENT"})
		if len(got) != 2 {
			t.Fatalf("got %v", types(got))
		}
		for _, v := range got {
			if !strings.Contains(strings.ToLower(v.Description), "rent") {
				t.Fatalf("got %+v", v)
			}
		}
	})
	t.Run("percent is literal", func(t *testing.T) {
		if got := e.list(t, s.user, app.TxFilter{Query: "%"}); len(got) != 0 {
			t.Fatalf("got %v", types(got))
		}
	})
	t.Run("unknown type or status", func(t *testing.T) {
		for _, f := range []app.TxFilter{{Type: "gift"}, {Status: "lost"}, {Limit: 101}} {
			var ve app.ValidationError
			if _, err := e.svc.Transactions(context.Background(), s.user, f); !errors.As(err, &ve) {
				t.Fatalf("%+v: err = %v", f, err)
			}
		}
	})
	t.Run("beneficiary with refund", func(t *testing.T) {
		f := e.scenario(t)
		e.event(t, f, payapp.PayoutFailed)
		got := types(e.list(t, f.user, app.TxFilter{BeneficiaryID: &f.ben}))
		slices.Sort(got)
		if !slices.Equal(got, []string{app.TypeRefund, app.TypeTransfer}) {
			t.Fatalf("got %v", got)
		}
	})
}

func TestTransactionPaging(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	for range 30 {
		e.salary(t, u, 100000)
	}
	ctx := context.Background()
	first, err := e.svc.Transactions(ctx, u, app.TxFilter{Limit: 25})
	if err != nil || len(first.Items) != 25 || first.NextCursor == "" {
		t.Fatalf("first page = %d items, cursor %q, %v", len(first.Items), first.NextCursor, err)
	}
	second, err := e.svc.Transactions(ctx, u, app.TxFilter{Limit: 25, Cursor: first.NextCursor})
	if err != nil || len(second.Items) != 5 || second.NextCursor != "" {
		t.Fatalf("second page = %d items, cursor %q, %v", len(second.Items), second.NextCursor, err)
	}
	seen := map[uuid.UUID]bool{}
	for _, v := range append(first.Items, second.Items...) {
		if seen[v.ID] {
			t.Fatalf("%s on both pages", v.ID)
		}
		seen[v.ID] = true
	}
	var ve app.ValidationError
	if _, err := e.svc.Transactions(ctx, u, app.TxFilter{Cursor: "not-a-cursor"}); !errors.As(err, &ve) {
		t.Fatalf("bad cursor: %v", err)
	}
}

// History keeps the label from when the money moved, even after the wallet
// is renamed and archived.
func TestDeletedDestinationKeepsLabel(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	ctx := context.Background()
	if _, err := e.dest.Withdraw(ctx, s.user, s.rent, uuid.New(), "30000"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dest.UpdateWallet(ctx, s.user, s.rent, destapp.WalletInput{Name: "Holiday", Category: "travel"}); err != nil {
		t.Fatal(err)
	}
	if err := e.dest.ArchiveWallet(ctx, s.user, s.rent); err != nil {
		t.Fatal(err)
	}
	got := byType(e.list(t, s.user, app.TxFilter{WalletID: &s.rent}), app.TypeWalletAllocation)
	if len(got) != 1 || got[0].Destination != "Wallet: Rent" {
		t.Fatalf("allocation = %+v", got)
	}
}

func TestTransactionDetail(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	ctx := context.Background()
	items := e.list(t, s.user, app.TxFilter{})
	sal, err := e.svc.Transaction(ctx, s.user, byType(items, app.TypeSalary)[0].ID)
	if err != nil || sal.ProviderReference == "" || !sal.ReceiptAvailable || sal.FeeKobo != 0 || sal.Fee != "0.00" {
		t.Fatalf("salary detail = %+v, %v", sal, err)
	}
	tr, err := e.svc.Transaction(ctx, s.user, byType(items, app.TypeTransfer)[0].ID)
	if err != nil || tr.ExecutionID == nil || tr.RuleID == nil || tr.Trigger != "manual" || tr.ReceiptAvailable {
		t.Fatalf("transfer detail = %+v, %v", tr, err)
	}
	if _, err := e.svc.Transaction(ctx, e.user(t), tr.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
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

// The period is cut by instants (clock_timestamp), because the ledger
// stamps created_at itself and its rows can't be edited.
func TestStatementReconciles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	ben := e.beneficiary(t, u)
	e.salary(t, u, 10000000)
	var t1 time.Time
	if err := e.pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&t1); err != nil {
		t.Fatal(err)
	}
	e.rule(t, u, splitapp.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: rent, AmountKind: "fixed", Amount: "30000", Priority: 1})
	e.rule(t, u, splitapp.RuleInput{Name: "Mum", DestinationType: "beneficiary", DestinationID: ben, AmountKind: "fixed", Amount: "10000", Priority: 2})
	if _, err := e.split.RunNow(ctx, u, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dest.Withdraw(ctx, u, rent, uuid.New(), "5000"); err != nil {
		t.Fatal(err)
	}
	st, err := e.svc.StatementBetween(ctx, u, t1, time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if st.OpeningKobo != 10000000 || !st.Reconciles() {
		t.Fatalf("statement = %+v", st)
	}
	live := e.balance(t, ledger.KindSalary, u) + e.balance(t, ledger.KindWallet, rent)
	if st.ClosingKobo != live || live != 9000000 {
		t.Fatalf("closing = %d, live balances = %d", st.ClosingKobo, live)
	}
	// The allocation is two lines: out of salary, into the wallet.
	var out, in bool
	for _, l := range st.Lines {
		if l.Description == "To Rent" && l.Account == "Salary account" && l.OutKobo == 3000000 {
			out = true
		}
		if l.Description == "To Rent" && l.Account == "Wallet: Rent" && l.InKobo == 3000000 {
			in = true
		}
	}
	if !out || !in || len(st.Lines) != 5 {
		t.Fatalf("lines = %+v", st.Lines)
	}
}

// A spreadsheet runs a cell that starts with = + - or @ as a formula. The
// CSV prefixes such cells with ' so customer text can never execute.
func TestStatementCSVEscapesFormulas(t *testing.T) {
	st := app.Statement{Customer: "Ada Obi", From: "2026-12-01", To: "2026-12-31", OpeningKobo: 100000, InKobo: 5000, ClosingKobo: 105000,
		Lines: []app.StatementLine{{Date: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), Reference: "@ref", Account: "Wallet: =x",
			Description: `=HYPERLINK("x")`, InKobo: 5000}}}
	var b bytes.Buffer
	if err := app.WriteStatementCSV(&b, st); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.HasPrefix(out, "Date,Reference,Account,Description,Money in,Money out\n") {
		t.Fatalf("header: %q", out)
	}
	if !strings.Contains(out, `'=HYPERLINK(""x"")`) || !strings.Contains(out, "'@ref") {
		t.Fatalf("not escaped: %q", out)
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if last := rows[len(rows)-1]; !strings.Contains(last, "Closing balance") || !strings.Contains(last, "1050.00") {
		t.Fatalf("last row = %q", last)
	}
}

func TestStatementValidation(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	cases := []struct{ from, to, field string }{
		{"2026-12-10", "2026-12-01", "to"},
		{"2025-01-01", "2026-02-05", "to"},
		{"2026-13-01", "2026-12-31", "from"},
		{"2026-12-01", "tomorrow", "to"},
	}
	for _, c := range cases {
		var ve app.ValidationError
		if _, err := e.svc.Statement(context.Background(), u, c.from, c.to); !errors.As(err, &ve) || ve.Fields[c.field] == "" {
			t.Errorf("%s..%s: err = %v; want field %s", c.from, c.to, err, c.field)
		}
	}
	if _, err := e.svc.Statement(context.Background(), u, "2026-12-01", "2026-12-31"); err != nil {
		t.Fatalf("valid period: %v", err)
	}
}

func TestReceiptOnlyWhenSuccessful(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	ctx := context.Background()
	tr := byType(e.list(t, s.user, app.TxFilter{}), app.TypeTransfer)[0]
	if _, err := e.svc.Receipt(ctx, s.user, tr.ID); !errors.Is(err, app.ErrReceiptUnavailable) {
		t.Fatalf("pending: %v", err)
	}
	e.event(t, s, payapp.PayoutSuccess)
	d, err := e.svc.Receipt(ctx, s.user, tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := pdf.Receipt(d, "Ada Obi")
	if err != nil || !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Fatalf("receipt pdf: %v", err)
	}
}

// FR-21: the dashboard's month figures. A withdrawal isn't salary, and a
// transfer counts as allocated only once the bank has paid it.
func TestDashboardFigures(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t)
	ctx := context.Background()
	if _, err := e.dest.Withdraw(ctx, s.user, s.rent, uuid.New(), "5000"); err != nil {
		t.Fatal(err)
	}
	d, err := e.svc.Dashboard(ctx, s.user)
	if err != nil {
		t.Fatal(err)
	}
	if d.SalaryReceivedKobo != 10000000 || d.AllocatedKobo != 3000000 || d.WalletTotalKobo != 2500000 ||
		d.UnallocatedKobo != 6500000 || d.ActiveRules != 2 || d.CanRunSplit || d.Allocated != "30,000.00" {
		t.Fatalf("dashboard = %+v", d)
	}
	// The salary was already split: what's left isn't offered for another
	// run (that would pay the same rules twice). A new salary is.
	e.salary(t, s.user, 5000000)
	if d, _ := e.svc.Dashboard(ctx, s.user); !d.CanRunSplit {
		t.Fatalf("new unsplit salary: canRunSplit = false")
	}
	if want := time.Now().In(app.Lagos).Format("January 2006"); d.Month != want {
		t.Fatalf("month = %q; want %q", d.Month, want)
	}
	e.event(t, s, payapp.PayoutSuccess)
	if d, _ = e.svc.Dashboard(ctx, s.user); d.AllocatedKobo != 4000000 {
		t.Fatalf("after the transfer is paid: allocated = %d", d.AllocatedKobo)
	}
	empty, err := e.svc.Dashboard(ctx, e.user(t))
	if err != nil || empty.CanRunSplit || empty.UnallocatedKobo != 0 {
		t.Fatalf("new customer = %+v, %v", empty, err)
	}
}

// A transfer sent more than once shows its attempts, and that it's retrying.
func TestTransferAttemptsInDetail(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t) // one send, still pending
	ctx := context.Background()
	payload, _ := json.Marshal(map[string]string{"transferId": s.transfer.String()})
	if err := e.pay.HandleSendTransfer(ctx, payload); err != nil {
		t.Fatal(err)
	}
	tr := byType(e.list(t, s.user, app.TxFilter{}), app.TypeTransfer)[0]
	if tr.Attempts != 2 || !tr.Retrying {
		t.Fatalf("list row = %+v", tr)
	}
	d, err := e.svc.Transaction(ctx, s.user, tr.ID)
	if err != nil || d.Attempts != 2 || d.LastAttemptAt == nil || !d.Retrying {
		t.Fatalf("detail = %+v, %v", d, err)
	}
}

// FR-32: an admin's simulated pay-in (provider reference SIM-…) is labelled
// as a test, so nobody mistakes it for a real salary.
func TestTestPayInLabelled(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user(t)
	acct, _ := ledgerpg.EnsureAccount(ctx, e.pool, ledger.KindSalary, &u)
	clearing, _ := ledgerpg.ProviderClearing(ctx, e.pool)
	ref := "SIM-" + uuid.NewString()
	entry, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "salary:monnify:" + ref, Kind: "salary_in",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -500000}, {AccountID: acct, Amount: 500000}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
		VALUES ($1,'monnify',$2,500000,now(),$3)`, u, ref, entry); err != nil {
		t.Fatal(err)
	}
	e.salary(t, u, 100000) // a real one
	items := e.list(t, u, app.TxFilter{})
	var test, real int
	for _, v := range items {
		switch v.Description {
		case "Salary received (test pay-in)":
			test++
		case "Salary received":
			real++
		}
	}
	if test != 1 || real != 1 {
		t.Fatalf("descriptions = %+v", items)
	}
	st, err := e.svc.StatementBetween(ctx, u, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil || st.Lines[0].Description != "Salary received (test pay-in)" {
		t.Fatalf("statement = %+v, %v", st.Lines, err)
	}
}

// FR-10: a wallet's lifetime totals agree with its ledger balance.
func TestWalletActivityTotals(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user(t)
	rent := e.wallet(t, u, "Rent")
	e.salary(t, u, 10000000)
	r, err := e.split.CreateRule(ctx, u, splitapp.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: rent, AmountKind: "fixed", Amount: "30000", Priority: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.split.SetStatus(ctx, u, r.ID, "active"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.split.RunNow(ctx, u, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.split.UpdateRule(ctx, u, r.ID, splitapp.RuleInput{Name: "Rent", AmountKind: "fixed", Amount: "10000", Priority: 1}); err != nil {
		t.Fatal(err)
	}
	e.salary(t, u, 10000000) // Run Now splits a new salary, never the same one again (FR-18)
	if _, err := e.split.RunNow(ctx, u, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dest.Withdraw(ctx, u, rent, uuid.New(), "5000"); err != nil {
		t.Fatal(err)
	}
	a, err := e.svc.WalletActivity(ctx, u, rent)
	if err != nil || a.AllocatedKobo != 4000000 || a.MovedBackKobo != 500000 || a.Allocated != "40,000.00" {
		t.Fatalf("activity = %+v, %v", a, err)
	}
	if bal := e.balance(t, ledger.KindWallet, rent); bal != a.AllocatedKobo-a.MovedBackKobo || bal != 3500000 {
		t.Fatalf("balance = %d", bal)
	}
	if _, err := e.svc.WalletActivity(ctx, e.user(t), rent); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
}

// FR-13: what has been sent to a beneficiary, and what is still on its way.
func TestBeneficiaryActivityTotals(t *testing.T) {
	e := newEnv(t)
	s := e.scenario(t) // ₦10,000 pending to the beneficiary
	ctx := context.Background()
	a, err := e.svc.BeneficiaryActivity(ctx, s.user, s.ben)
	if err != nil || a.SentKobo != 0 || a.PendingKobo != 1000000 {
		t.Fatalf("pending: %+v, %v", a, err)
	}
	e.event(t, s, payapp.PayoutSuccess)
	if a, _ = e.svc.BeneficiaryActivity(ctx, s.user, s.ben); a.SentKobo != 1000000 || a.PendingKobo != 0 || a.Sent != "10,000.00" {
		t.Fatalf("paid: %+v", a)
	}
	if _, err := e.svc.BeneficiaryActivity(ctx, e.user(t), s.ben); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
}

// person is a customer with a unique email, at the given KYC status ("" for
// no KYC case yet), with or without a salary account.
func (e *env) person(t *testing.T, kyc string, account bool) (uuid.UUID, string) {
	t.Helper()
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	var id uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO users (first_name, last_name, email, password_hash, email_verified_at)
		VALUES ('Ada','Obi',$1,'x',now()) RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if kyc != "" {
		if _, err := e.pool.Exec(ctx, `INSERT INTO kyc_cases (user_id, status, phone) VALUES ($1, $2, '+2348012345678')`, id, kyc); err != nil {
			t.Fatal(err)
		}
	}
	if account {
		if _, err := e.pool.Exec(ctx, `INSERT INTO virtual_accounts (user_id, provider, account_reference, bank_name, bank_code, account_number, account_name)
			VALUES ($1, 'test', $2, 'Wema Bank', '035', '1234567890', 'PaySplit/Ada Obi')`, id, "ref-"+id.String()); err != nil {
			t.Fatal(err)
		}
	}
	return id, email
}

// payment records a salary payment paid at a given time, with its ledger
// credit, and returns its ID.
func (e *env) payment(t *testing.T, user uuid.UUID, kobo int64, paidAt time.Time, ref string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	acct, _ := ledgerpg.EnsureAccount(ctx, e.pool, ledger.KindSalary, &user)
	clearing, _ := ledgerpg.ProviderClearing(ctx, e.pool)
	entry, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "salary:test:" + ref, Kind: "salary_in",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -kobo}, {AccountID: acct, Amount: kobo}}})
	if err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
		VALUES ($1,'test',$2,$3,$4,$5) RETURNING id`, user, ref, kobo, paidAt, entry).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAdminStatsAndEligibility(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	before, err := e.svc.AdminStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ready, readyEmail := e.person(t, "approved", true)
	_, waitingEmail := e.person(t, "approved", false)
	_, freshEmail := e.person(t, "", false)
	adminEmail := dbtest.UniqueEmail(t)
	if _, err := e.pool.Exec(ctx, `INSERT INTO users (first_name, last_name, email, password_hash, role) VALUES ('Ad','Min',$1,'x','admin')`, adminEmail); err != nil {
		t.Fatal(err)
	}
	e.payment(t, ready, 5000000, time.Now(), "MNFY|"+uuid.NewString())
	e.payment(t, ready, 100000, time.Now(), "SIM-"+uuid.NewString())

	after, err := e.svc.AdminStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Other tests share the database, so check what we added, not totals.
	if after.TotalUsers != after.VerifiedUsers+after.UnverifiedUsers {
		t.Fatalf("total %d != verified %d + unverified %d", after.TotalUsers, after.VerifiedUsers, after.UnverifiedUsers)
	}
	if after.TotalUsers-before.TotalUsers < 3 || after.VerifiedUsers-before.VerifiedUsers < 2 || after.UnverifiedUsers-before.UnverifiedUsers < 1 {
		t.Fatalf("before %+v after %+v", before, after)
	}
	if after.SalaryPaidKobo-before.SalaryPaidKobo < 5100000 || after.TestSalaryPaidKobo-before.TestSalaryPaidKobo < 100000 {
		t.Fatalf("salary paid before %+v after %+v", before, after)
	}

	if page, err := e.svc.AdminUsers(ctx, app.UserFilter{Query: adminEmail}); err != nil || len(page.Items) != 0 {
		t.Fatalf("admins are not customers: %+v, %v", page, err)
	}
	for email, want := range map[string]struct {
		eligible bool
		reason   string
		kyc      string
	}{
		readyEmail:   {true, "", "approved"},
		waitingEmail: {false, "Salary account is still being set up", "approved"},
		freshEmail:   {false, "Identity verification not finished", "not_started"},
	} {
		page, err := e.svc.AdminUsers(ctx, app.UserFilter{Query: strings.ToUpper(email[1:])})
		if err != nil || len(page.Items) != 1 || page.Total != 1 || page.Pages != 1 {
			t.Fatalf("search %s = %+v, %v", email, page, err)
		}
		u := page.Items[0]
		if u.Email != email || u.Eligible != want.eligible || u.IneligibleReason != want.reason || u.KycStatus != want.kyc || u.Name != "Ada Obi" {
			t.Errorf("%s = %+v; want %+v", email, u, want)
		}
	}
}

// The admin list's columns (Figma "All Employee"): where the customer is,
// how they verified, their salary account, what has been paid in, payday
// and whether this month's salary has arrived.
func TestAdminUserColumns(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	paid, paidEmail := e.person(t, "approved", true)
	if _, err := e.pool.Exec(ctx, `UPDATE kyc_cases SET country = 'NG', id_type = 'nin', id_last4 = '6789',
		identity_passed_at = now(), selfie_passed_at = now() WHERE user_id = $1`, paid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO salary_schedules (user_id, day) VALUES ($1, 28)`, paid); err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(app.Lagos)
	lastMonth := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, app.Lagos).AddDate(0, -1, 0)
	e.payment(t, paid, 100000000, lastMonth, "MNFY|"+uuid.NewString())
	e.payment(t, paid, 25000000, now, "SIM-"+uuid.NewString())
	_, idleEmail := e.person(t, "approved", true)
	_, pendingEmail := e.person(t, "pending_review", false)

	row := func(email string, kyc string) (app.AdminUserRow, bool) {
		t.Helper()
		page, err := e.svc.AdminUsers(ctx, app.UserFilter{Query: email, Kyc: kyc})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) == 0 {
			return app.AdminUserRow{}, false
		}
		return page.Items[0], true
	}
	p, _ := row(paidEmail, "")
	if p.Country != "NG" || p.IDType != "nin" || p.SalaryAccount == nil || p.SalaryAccount.AccountNumber != "******7890" ||
		p.SalaryAccount.BankName != "Wema Bank" || p.TotalPaidKobo != 125000000 || p.TotalPaid != "1,250,000.00" ||
		p.SalaryDay != 28 || p.LastSalaryKobo != 25000000 || p.LastSalary != "250,000.00" || !p.PaidThisMonth {
		t.Errorf("paid row = %+v", p)
	}
	i, _ := row(idleEmail, "")
	if i.TotalPaidKobo != 0 || i.LastSalary != "" || i.SalaryDay != 0 || i.PaidThisMonth || i.Country != "" {
		t.Errorf("idle row = %+v", i)
	}
	if _, ok := row(pendingEmail, "verified"); ok {
		t.Error("pending customer listed as verified")
	}
	if _, ok := row(pendingEmail, "unverified"); !ok {
		t.Error("pending customer missing from unverified")
	}
	if _, ok := row(paidEmail, "unverified"); ok {
		t.Error("verified customer listed as unverified")
	}
	if page, err := e.svc.AdminUsers(ctx, app.UserFilter{Query: paidEmail, Kyc: "verified"}); err != nil || page.Total != 1 {
		t.Errorf("verified count = %+v, %v", page, err)
	}
	var v app.ValidationError
	if _, err := e.svc.AdminUsers(ctx, app.UserFilter{Kyc: "maybe"}); !errors.As(err, &v) || v.Fields["kyc"] == "" {
		t.Errorf("bad kyc filter = %v", err)
	}

	d, err := e.svc.AdminUser(ctx, paid)
	if err != nil {
		t.Fatal(err)
	}
	if d.IDLast4 != "6789" || d.IdentityPassedAt == nil || d.SelfiePassedAt == nil || d.SalaryDay != 28 || d.Country != "NG" {
		t.Errorf("detail = %+v", d)
	}
}

func TestAdminStatsPending(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	before, err := e.svc.AdminStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e.person(t, "pending_review", false)
	e.person(t, "in_progress", false)
	e.person(t, "", false)
	after, err := e.svc.AdminStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.PendingUsers-before.PendingUsers < 2 || after.PendingUsers > after.UnverifiedUsers {
		t.Fatalf("pending before %+v after %+v", before, after)
	}
}

func TestAdminSalaryPaymentsFilter(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u, email := e.person(t, "approved", true)
	e.rule(t, u, splitapp.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: e.wallet(t, u, "Rent"), AmountKind: "fixed", Amount: "1000", Priority: 1})
	march := func(day int) time.Time { return time.Date(2026, 3, day, 12, 0, 0, 0, app.Lagos) }
	split := e.payment(t, u, 10000000, march(10), "MNFY|"+uuid.NewString())
	payload, _ := json.Marshal(map[string]any{"userId": u.String(), "salaryPaymentId": split.String(), "amountKobo": 10000000})
	if err := e.split.HandleAutoSplit(ctx, payload); err != nil {
		t.Fatal(err)
	}
	unsplit := e.payment(t, u, 20000000, march(20), "SIM-"+uuid.NewString())

	ids := func(f app.SalaryFilter) []uuid.UUID {
		t.Helper()
		page, err := e.svc.AdminSalaryPayments(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var out []uuid.UUID
		for _, r := range page.Items {
			out = append(out, r.ID)
		}
		return out
	}
	page, err := e.svc.AdminSalaryPayments(ctx, app.SalaryFilter{Query: email})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("by email = %+v, %v", page, err)
	}
	newest, oldest := page.Items[0], page.Items[1]
	if newest.ID != unsplit || newest.SplitStatus != "not_split" || !newest.Test || newest.Customer != "Ada Obi" || newest.Amount != "200,000.00" {
		t.Fatalf("unsplit row = %+v", newest)
	}
	if oldest.ID != split || oldest.SplitStatus != "successful" || oldest.Test || oldest.Email != email || oldest.UserID != u {
		t.Fatalf("split row = %+v", oldest)
	}
	mid := march(15)
	if got := ids(app.SalaryFilter{Query: email, From: &mid}); !slices.Equal(got, []uuid.UUID{unsplit}) {
		t.Fatalf("from the 15th = %v", got)
	}
	if got := ids(app.SalaryFilter{Query: email, To: &mid}); !slices.Equal(got, []uuid.UUID{split}) {
		t.Fatalf("before the 15th = %v", got)
	}
	if got := ids(app.SalaryFilter{Query: email, SplitStatus: "not_split"}); !slices.Equal(got, []uuid.UUID{unsplit}) {
		t.Fatalf("not split = %v", got)
	}
	if _, err := e.svc.AdminSalaryPayments(ctx, app.SalaryFilter{SplitStatus: "bogus"}); err == nil {
		t.Fatal("an unknown split status should be refused")
	}
}

// FR-32: the admin follows a pay-in: was the salary confirmed, and what did
// the automatic split do with it, rule by rule.
func TestPayInRunView(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u, _ := e.person(t, "approved", true)
	var admin uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO users (first_name, last_name, email, password_hash, role) VALUES ('Ad','Min',$1,'x','admin') RETURNING id`,
		dbtest.UniqueEmail(t)).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	e.rule(t, u, splitapp.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: e.wallet(t, u, "Rent"), AmountKind: "fixed", Amount: "30000", Priority: 1})
	res, err := e.pay.PayIn(ctx, admin, u, "100000")
	if err != nil || res.Outcome != payapp.OutcomeCredited {
		t.Fatalf("pay-in = %+v, %v", res, err)
	}

	before, err := e.svc.AdminPayIn(ctx, res.ID)
	if err != nil || !before.SalaryConfirmed || before.Split != nil || before.UserID != u || before.Amount != "100,000.00" || before.Outcome != "credited" {
		t.Fatalf("before the split = %+v, %v", before, err)
	}
	var payment uuid.UUID
	if err := e.pool.QueryRow(ctx, `SELECT id FROM salary_payments WHERE provider_reference = $1`, res.Reference).Scan(&payment); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"userId": u.String(), "salaryPaymentId": payment.String(), "amountKobo": 10000000})
	if err := e.split.HandleAutoSplit(ctx, payload); err != nil {
		t.Fatal(err)
	}
	v, err := e.svc.AdminPayIn(ctx, res.ID)
	if err != nil || v.Split == nil {
		t.Fatalf("after the split = %+v, %v", v, err)
	}
	if v.Split.Status != "successful" || v.Split.Allocated != "30,000.00" || v.Split.Remaining != "70,000.00" || len(v.Split.Lines) != 1 ||
		v.Split.Lines[0].Priority != 1 || v.Split.Lines[0].Destination != "Rent" || v.Split.Lines[0].Outcome != "allocated" {
		t.Fatalf("split = %+v", v.Split)
	}

	// A pay-in the provider never confirmed: no salary, so no split.
	var lost uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO admin_pay_ins (admin_id, user_id, amount_kobo, reference, outcome) VALUES ($1, $2, 5000, $3, 'credited') RETURNING id`,
		admin, u, "SIM-"+uuid.NewString()).Scan(&lost); err != nil {
		t.Fatal(err)
	}
	if v, err := e.svc.AdminPayIn(ctx, lost); err != nil || v.SalaryConfirmed || v.Split != nil {
		t.Fatalf("unconfirmed = %+v, %v", v, err)
	}
	// Other packages record pay-ins in the same database, so look for ours.
	runs, err := e.svc.AdminPayIns(ctx, 20)
	if err != nil || !slices.ContainsFunc(runs, func(r app.PayInRunView) bool { return r.ID == lost && r.Split == nil }) {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	if _, err := e.svc.AdminPayIn(ctx, uuid.New()); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("unknown run: %v", err)
	}
}

// identity is the identity service as main wires it, with reporting's
// closure check (FR-25).
func (e *env) identity(t *testing.T) *identityapp.Service {
	t.Helper()
	ids, err := identityapp.NewService(identitypg.NewStore(e.pool), argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}, time.Now, "https://app.test")
	if err != nil {
		t.Fatal(err)
	}
	ids.Closure = e.svc.ClosureBlocker
	return ids
}

// customer returns the user with password Salary2026, ready to sign in.
func (e *env) customerUser(t *testing.T, ids *identityapp.Service, id uuid.UUID) identitydomain.User {
	t.Helper()
	ctx := context.Background()
	phc, _ := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}.Hash("Salary2026")
	if _, err := e.pool.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, id, phc); err != nil {
		t.Fatal(err)
	}
	u, err := ids.Store.UserByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// paidOut is a customer whose ₦10,000 salary all went to a beneficiary,
// with the transfer sent and still pending: no balance anywhere.
func (e *env) paidOut(t *testing.T) scene {
	t.Helper()
	ctx := context.Background()
	s := scene{user: e.user(t)}
	s.ben = e.beneficiary(t, s.user)
	e.salary(t, s.user, 1000000)
	e.rule(t, s.user, splitapp.RuleInput{Name: "Mum", DestinationType: "beneficiary", DestinationID: s.ben, AmountKind: "fixed", Amount: "10000", Priority: 1})
	if _, err := e.split.RunNow(ctx, s.user, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT id, reference FROM transfers WHERE user_id = $1`, s.user).Scan(&s.transfer, &s.ref); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{"transferId": s.transfer.String()})
	if err := e.pay.HandleSendTransfer(ctx, payload); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCloseAccountBlockedByBalance(t *testing.T) {
	e := newEnv(t)
	ids := e.identity(t)
	s := e.scenario(t) // money in salary and in the Rent wallet
	u := e.customerUser(t, ids, s.user)
	var ve identityapp.ValidationError
	if err := ids.CloseAccount(context.Background(), u, "Salary2026", identityapp.RequestMeta{}); !errors.As(err, &ve) ||
		ve.Fields["account"] != "Move the money out of your wallets and salary account first" {
		t.Fatalf("close with money left: %v", err)
	}
	if n := e.countRows(t, `SELECT count(*) FROM users WHERE id = $1 AND closed_at IS NULL`, s.user); n != 1 {
		t.Fatal("the account was closed")
	}
}

func TestCloseAccountBlockedByPendingTransfer(t *testing.T) {
	e := newEnv(t)
	ids := e.identity(t)
	s := e.paidOut(t)
	u := e.customerUser(t, ids, s.user)
	var ve identityapp.ValidationError
	if err := ids.CloseAccount(context.Background(), u, "Salary2026", identityapp.RequestMeta{}); !errors.As(err, &ve) ||
		ve.Fields["account"] != "Wait for your transfers in progress to finish" {
		t.Fatalf("close with a pending transfer: %v", err)
	}
}

// Money arriving while the customer presses Close: the credit holds the
// salary account's lock, so closing waits for it, then sees the money and
// refuses. Without the wait the check sees ₦0 and a closed account ends up
// holding money its owner can no longer reach.
func TestCloseAccountWaitsForMoneyArriving(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ids := e.identity(t)
	s := e.paidOut(t)
	e.event(t, s, payapp.PayoutSuccess) // nothing left: the account could close
	u := e.customerUser(t, ids, s.user)

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	salary, err := ledgerpg.LockOwnedAccount(ctx, tx, ledger.KindSalary, s.user)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- ids.CloseAccount(ctx, u, "Salary2026", identityapp.RequestMeta{}) }()
	select {
	case err := <-done:
		t.Fatalf("closing didn't wait for the money arriving: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	clearing, _ := ledgerpg.ProviderClearing(ctx, tx)
	if _, err := ledgerpg.Post(ctx, tx, ledger.Entry{Reference: "salary:test:" + uuid.NewString(), Kind: "salary_in",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -50000}, {AccountID: salary, Amount: 50000}}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var ve identityapp.ValidationError
	if err := <-done; !errors.As(err, &ve) || ve.Fields["account"] != "Move the money out of your wallets and salary account first" {
		t.Fatalf("close after money arrived: %v", err)
	}
	if n := e.countRows(t, `SELECT count(*) FROM users WHERE id = $1 AND closed_at IS NULL`, s.user); n != 1 {
		t.Fatal("closed an account holding money")
	}
}

// FR-25: an empty account closes; its records stay; nobody can sign in.
func TestCloseAccount(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ids := e.identity(t)
	s := e.paidOut(t)
	e.event(t, s, payapp.PayoutSuccess)
	u := e.customerUser(t, ids, s.user)
	meta := identityapp.RequestMeta{IP: "198.18.9.9"}
	if _, _, _, err := ids.Login(ctx, u.Email, "Salary2026", identitydomain.RoleCustomer, meta); err != nil {
		t.Fatal(err)
	}
	entries := e.countRows(t, `SELECT count(*) FROM postings p JOIN ledger_accounts a ON a.id = p.account_id WHERE a.owner_id = $1`, s.user)

	if err := ids.CloseAccount(ctx, u, "NotMyPass1", meta); !errors.Is(err, identityapp.ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := ids.CloseAccount(ctx, u, "Salary2026", meta); err != nil {
		t.Fatalf("close: %v", err)
	}
	if n := e.countRows(t, `SELECT count(*) FROM users WHERE id = $1 AND closed_at IS NOT NULL`, s.user); n != 1 {
		t.Fatal("not closed")
	}
	if n := e.countRows(t, `SELECT count(*) FROM sessions WHERE user_id = $1`, s.user); n != 0 {
		t.Fatalf("sessions left: %d", n)
	}
	if _, _, _, err := ids.Login(ctx, u.Email, "Salary2026", identitydomain.RoleCustomer, meta); !errors.Is(err, identityapp.ErrAccountClosed) {
		t.Fatalf("login after closing: %v", err)
	}
	if n := e.countRows(t, `SELECT count(*) FROM postings p JOIN ledger_accounts a ON a.id = p.account_id WHERE a.owner_id = $1`, s.user); n != entries || n == 0 {
		t.Fatalf("ledger rows %d → %d; records must be kept", entries, n)
	}
	if n := e.countRows(t, `SELECT count(*) FROM audit_events WHERE action = 'account_closed' AND target_id = $1`, s.user.String()); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
	if n := e.countRows(t, `SELECT count(*) FROM jobs WHERE kind = 'email.send' AND payload->>'template' = 'account_closed' AND payload->>'to' = $1`, u.Email); n != 1 {
		t.Fatalf("emails = %d", n)
	}
	// Admins see the account as closed and can't pay into it.
	page, err := e.svc.AdminUsers(ctx, app.UserFilter{Query: u.Email})
	if err != nil || len(page.Items) != 1 || !page.Items[0].Closed || page.Items[0].Eligible || page.Items[0].IneligibleReason != "Account closed" {
		t.Fatalf("admin row = %+v, %v", page, err)
	}
}

func (e *env) countRows(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// FR-24: the monthly summary's figures and who gets one, for a Lagos month.
func TestMonthlyFigures(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s := scene{user: e.user(t)}
	s.rent = e.wallet(t, s.user, "Rent")
	s.ben = e.beneficiary(t, s.user)
	e.salary(t, s.user, 10000000)
	e.rule(t, s.user, splitapp.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: s.rent, AmountKind: "fixed", Amount: "30000", Priority: 1})
	e.rule(t, s.user, splitapp.RuleInput{Name: "Mum", DestinationType: "beneficiary", DestinationID: s.ben, AmountKind: "fixed", Amount: "10000", Priority: 2})
	car := e.wallet(t, s.user, "Car")
	e.rule(t, s.user, splitapp.RuleInput{Name: "Car", DestinationType: "wallet", DestinationID: car, AmountKind: "fixed", Amount: "500000", Priority: 3})
	if _, err := e.split.RunNow(ctx, s.user, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT id, reference FROM transfers WHERE user_id = $1`, s.user).Scan(&s.transfer, &s.ref); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{"transferId": s.transfer.String()})
	if err := e.pay.HandleSendTransfer(ctx, payload); err != nil {
		t.Fatal(err)
	}
	e.event(t, s, payapp.PayoutSuccess)

	now := time.Now().In(app.Lagos)
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, app.Lagos)
	to := from.AddDate(0, 1, 0)
	f, err := e.svc.MonthlyFigures(ctx, s.user, from, to)
	if err != nil || f.SalaryReceived != 10000000 || f.ToWallets != 3000000 || f.ToBeneficiaries != 1000000 || f.Skipped != 1 || f.Runs != 1 {
		t.Fatalf("figures = %+v, %v", f, err)
	}
	who, err := e.svc.ActiveCustomers(ctx, from, to)
	if err != nil || !slices.ContainsFunc(who, func(r app.MonthRecipient) bool { return r.UserID == s.user && r.FirstName == "Ada" }) {
		t.Fatalf("active customers lack this one: %v", err)
	}
	who, err = e.svc.ActiveCustomers(ctx, from.AddDate(0, -1, 0), from)
	if err != nil || slices.ContainsFunc(who, func(r app.MonthRecipient) bool { return r.UserID == s.user }) {
		t.Fatalf("last month's list has this customer: %v", err)
	}
}

// The dashboard's cash-flow chart: per Lagos month, oldest first, money put
// in wallets and money the bank confirmed paid to beneficiaries.
func TestCashFlow(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s := scene{user: e.user(t)}
	s.rent = e.wallet(t, s.user, "Rent")
	s.ben = e.beneficiary(t, s.user)
	e.salary(t, s.user, 10000000)
	e.rule(t, s.user, splitapp.RuleInput{Name: "Rent", DestinationType: "wallet", DestinationID: s.rent, AmountKind: "fixed", Amount: "30000", Priority: 1})
	e.rule(t, s.user, splitapp.RuleInput{Name: "Mum", DestinationType: "beneficiary", DestinationID: s.ben, AmountKind: "fixed", Amount: "10000", Priority: 2})
	if _, err := e.split.RunNow(ctx, s.user, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT id, reference FROM transfers WHERE user_id = $1`, s.user).Scan(&s.transfer, &s.ref); err != nil {
		t.Fatal(err)
	}

	flow, err := e.svc.CashFlow(ctx, s.user, 6)
	if err != nil || len(flow) != 6 {
		t.Fatalf("cash flow = %+v, %v", flow, err)
	}
	this := flow[5]
	if want := time.Now().In(app.Lagos).Format("2006-01"); this.Month != want {
		t.Fatalf("last month = %q; want this month %q", this.Month, want)
	}
	if this.ToWalletsKobo != 3000000 || this.ToWallets != "30,000.00" || this.ToBeneficiariesKobo != 0 {
		t.Fatalf("before the bank confirms the transfer: %+v", this)
	}
	for i, m := range flow[:5] {
		if m.ToWalletsKobo != 0 || m.ToBeneficiariesKobo != 0 || m.Month >= flow[i+1].Month {
			t.Fatalf("month %d = %+v (want empty, oldest first)", i, m)
		}
	}

	payload, _ := json.Marshal(map[string]string{"transferId": s.transfer.String()})
	if err := e.pay.HandleSendTransfer(ctx, payload); err != nil {
		t.Fatal(err)
	}
	e.event(t, s, payapp.PayoutSuccess)
	if flow, _ = e.svc.CashFlow(ctx, s.user, 6); flow[5].ToBeneficiariesKobo != 1000000 {
		t.Fatalf("after the transfer is paid: %+v", flow[5])
	}

	for _, n := range []int{0, 13} {
		var v app.ValidationError
		if _, err := e.svc.CashFlow(ctx, s.user, n); !errors.As(err, &v) {
			t.Fatalf("CashFlow(%d) err = %v; want a validation error", n, err)
		}
	}
}
