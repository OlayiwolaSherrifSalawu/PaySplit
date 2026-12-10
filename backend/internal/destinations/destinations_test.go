// Integration tests for wallets and beneficiaries (FR-09/10/12/13).
package destinations_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/bankdir"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/app"
	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

type env struct {
	svc  *app.Service
	pool *pgxpool.Pool
	bank *fakebank.Provider
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	e := &env{pool: pool, bank: &fakebank.Provider{}}
	e.svc = app.NewService(postgres.NewStore(pool), bankdir.New(e.bank), time.Now)
	return e
}

func (e *env) user(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash) VALUES ('Ada','Obi',$1,'x') RETURNING id`,
		dbtest.UniqueEmail(t)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func field(err error, name string) bool {
	var ve app.ValidationError
	return errors.As(err, &ve) && ve.Fields[name] != ""
}

// fund moves money into a wallet's ledger account directly (M4 does this
// through the split engine).
func (e *env) fund(t *testing.T, wallet uuid.UUID, kobo int64) {
	t.Helper()
	ctx := context.Background()
	acct, err := ledgerpg.FindAccount(ctx, e.pool, ledger.KindWallet, wallet)
	if err != nil {
		t.Fatal(err)
	}
	clearing, _ := ledgerpg.ProviderClearing(ctx, e.pool)
	if _, err := ledgerpg.Post(ctx, e.pool, ledger.Entry{Reference: "test-fund:" + uuid.NewString(), Kind: "test",
		Postings: []ledger.Posting{{AccountID: clearing, Amount: -kobo}, {AccountID: acct, Amount: kobo}}}); err != nil {
		t.Fatal(err)
	}
}

func TestWalletCreateAndList(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "  Rent  ", Category: "savings", Target: "500000"})
	if err != nil || w.Name != "Rent" || w.TargetKobo == nil || *w.TargetKobo != 50000000 || w.Target != "500,000.00" {
		t.Fatalf("created = %+v, %v", w, err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Savings", Category: "savings", Target: ""}); err != nil {
		t.Fatal(err)
	}
	e.fund(t, w.ID, 12500000)
	list, err := e.svc.ListWallets(ctx, u)
	if err != nil || len(list) != 2 || list[0].Name != "Rent" || list[0].BalanceKobo != 12500000 || list[0].Balance != "125,000.00" ||
		list[0].ProgressPercent != 25 || list[1].TargetKobo != nil || list[1].ProgressPercent != 0 {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

func TestWalletValidation(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "   ", Category: "savings", Target: ""}); !field(err, "name") {
		t.Errorf("blank name: %v", err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "This wallet name is far too long to be useful ok", Category: "savings", Target: ""}); !field(err, "name") {
		t.Errorf("long name: %v", err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: "1.234"}); !field(err, "target") {
		t.Errorf("bad target: %v", err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: ""}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "rent", Category: "savings", Target: ""}); !field(err, "name") {
		t.Errorf("duplicate name (any case): %v", err)
	}
}

func TestWalletLimit(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	for i := range app.MaxWallets {
		if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "W" + string(rune('a'+i)), Category: "savings", Target: ""}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "One more", Category: "savings", Target: ""}); !field(err, "name") {
		t.Fatalf("11th wallet: %v", err)
	}
}

func TestWalletUpdate(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: "500000"})
	got, err := e.svc.UpdateWallet(ctx, u, w.ID, app.WalletInput{Name: "House rent", Category: "rent", Target: ""})
	if err != nil || got.Name != "House rent" || got.TargetKobo != nil {
		t.Fatalf("updated = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateWallet(ctx, e.user(t), w.ID, app.WalletInput{Name: "Mine now", Category: "rent", Target: ""}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another user's wallet: %v", err)
	}
}

func TestArchiveWallet(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	empty, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Empty", Category: "savings", Target: ""})
	funded, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Funded", Category: "savings", Target: ""})
	e.fund(t, funded.ID, 100)
	if err := e.svc.ArchiveWallet(ctx, e.user(t), empty.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another user: %v", err)
	}
	if err := e.svc.ArchiveWallet(ctx, u, funded.ID); !errors.Is(err, app.ErrWalletNotEmpty) {
		t.Fatalf("funded: %v", err)
	}
	if err := e.svc.ArchiveWallet(ctx, u, empty.ID); err != nil {
		t.Fatal(err)
	}
	list, _ := e.svc.ListWallets(ctx, u)
	if len(list) != 1 || list[0].Name != "Funded" {
		t.Fatalf("list = %+v", list)
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Empty", Category: "savings", Target: ""}); err != nil {
		t.Fatalf("name reusable after archiving: %v", err)
	}
}

func TestResolveAndAddBeneficiary(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	name, err := e.svc.ResolveAccount(ctx, "044", "1234567890")
	if err != nil || name != "Ahamad Musa" {
		t.Fatalf("resolve = %q, %v", name, err)
	}
	b, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "044", AccountNumber: "1234567890", Category: "family"})
	if err != nil || b.AccountName != "Ahamad Musa" || b.BankName != "Access Bank" || b.AccountNumber != "1234567890" {
		t.Fatalf("added = %+v, %v", b, err)
	}
	if _, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "044", AccountNumber: "1234567890", Category: "family"}); !errors.Is(err, app.ErrBeneficiaryExists) {
		t.Fatalf("duplicate: %v", err)
	}
	list, _ := e.svc.ListBeneficiaries(ctx, u)
	if len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
	if err := e.svc.DeleteBeneficiary(ctx, e.user(t), b.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another user's delete: %v", err)
	}
	if err := e.svc.DeleteBeneficiary(ctx, u, b.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.ListBeneficiaries(ctx, u); len(list) != 0 {
		t.Fatalf("after delete = %+v", list)
	}
}

func TestBeneficiaryValidation(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	for _, n := range []string{"", "123", "12345678901", "12345abcde"} {
		if _, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "044", AccountNumber: n, Category: "family"}); !field(err, "accountNumber") {
			t.Errorf("number %q: %v", n, err)
		}
	}
	if _, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "999", AccountNumber: "1234567890", Category: "family"}); !field(err, "bankCode") {
		t.Errorf("unknown bank: %v", err)
	}
	if _, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "058", AccountNumber: "0000000000", Category: "family"}); !field(err, "accountNumber") {
		t.Errorf("account the bank doesn't know: %v", err)
	}
	e.bank.Fail = paymentsapp.ErrProviderUnavailable
	if _, err := e.svc.ResolveAccount(ctx, "044", "1234567890"); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Errorf("provider down: %v", err)
	}
}

func (e *env) salary(t *testing.T, user uuid.UUID) int64 {
	t.Helper()
	acct, err := ledgerpg.FindAccount(context.Background(), e.pool, ledger.KindSalary, user)
	if err != nil {
		return 0
	}
	b, _ := ledgerpg.Balance(context.Background(), e.pool, acct)
	return b
}

// FR-11: money in a wallet can go back to the salary account.
func TestWithdrawToSalary(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: ""})
	e.fund(t, w.ID, 500000)
	got, err := e.svc.Withdraw(ctx, u, w.ID, uuid.New(), "2000")
	if err != nil || got.BalanceKobo != 300000 || got.Balance != "3,000.00" {
		t.Fatalf("wallet = %+v, %v", got, err)
	}
	if s := e.salary(t, u); s != 200000 {
		t.Fatalf("salary = %d", s)
	}
}

func TestWithdrawValidationAndOwnership(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: ""})
	e.fund(t, w.ID, 500000)
	for _, amount := range []string{"0", "abc", "5000.01"} {
		if _, err := e.svc.Withdraw(ctx, u, w.ID, uuid.New(), amount); !field(err, "amount") {
			t.Errorf("%q: err = %v", amount, err)
		}
	}
	if _, err := e.svc.Withdraw(ctx, e.user(t), w.ID, uuid.New(), "10"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
}

// Five withdrawals of ₦2,000 at once from ₦5,000: the locks let two
// through and refuse the rest, so the wallet never goes below zero.
func TestConcurrentWithdrawsCannotOverdraw(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: ""})
	e.fund(t, w.ID, 500000)
	var wg sync.WaitGroup
	var ok atomic.Int32
	for range 5 {
		wg.Go(func() {
			if _, err := e.svc.Withdraw(ctx, u, w.ID, uuid.New(), "2000"); err == nil {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 2 || e.salary(t, u) != 400000 {
		t.Fatalf("succeeded = %d, salary = %d", ok.Load(), e.salary(t, u))
	}
}

// A split holds the customer's salary account lock while it pays wallets
// and beneficiaries. Archiving a wallet or removing a beneficiary must wait
// for it, or a split could pay a destination that was just removed.
func TestRemovingDestinationsWaitsForSplitLock(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: ""})
	b, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "044", AccountNumber: "1234567890", Category: "family"})
	if err != nil {
		t.Fatal(err)
	}
	split, err := e.pool.Begin(ctx) // stands in for a running split
	if err != nil {
		t.Fatal(err)
	}
	defer split.Rollback(ctx)
	if _, err := ledgerpg.LockOwnedAccount(ctx, split, ledger.KindSalary, u); err != nil {
		t.Fatal(err)
	}
	for name, remove := range map[string]func(context.Context) error{
		"archive wallet":     func(c context.Context) error { return e.svc.ArchiveWallet(c, u, w.ID) },
		"delete beneficiary": func(c context.Context) error { return e.svc.DeleteBeneficiary(c, u, b.ID) },
	} {
		short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		err := remove(short)
		cancel()
		if err == nil {
			t.Errorf("%s did not wait for the split's lock", name)
		}
	}
}

func TestWalletCategoryRequired(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent"}); !field(err, "category") {
		t.Fatalf("missing category: %v", err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "yachts"}); !field(err, "category") {
		t.Fatalf("unknown category: %v", err)
	}
	long := app.WalletInput{Name: "Rent", Category: "rent", Description: string(make([]byte, 201))}
	if _, err := e.svc.CreateWallet(ctx, u, long); !field(err, "description") {
		t.Fatalf("long description: %v", err)
	}
	w, err := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "rent", Description: " Lagos flat "})
	if err != nil || w.Category != "rent" || w.Description != "Lagos flat" {
		t.Fatalf("created = %+v, %v", w, err)
	}
	w, err = e.svc.UpdateWallet(ctx, u, w.ID, app.WalletInput{Name: "Rent", Category: "bills", Target: "100000"})
	if err != nil || w.Category != "bills" || w.Description != "" {
		t.Fatalf("updated = %+v, %v", w, err)
	}
	if list, _ := e.svc.ListWallets(ctx, u); len(list) != 1 || list[0].Category != "bills" {
		t.Fatalf("list = %+v", list)
	}
}

func TestBeneficiaryDetailsAndEdit(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	if _, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "044", AccountNumber: "1234567890"}); !field(err, "category") {
		t.Fatalf("missing category: %v", err)
	}
	b, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "044", AccountNumber: "1234567890",
		Nickname: " Mum ", Category: "family", Narration: "Monthly upkeep"})
	if err != nil || b.Nickname != "Mum" || b.Category != "family" || b.Narration != "Monthly upkeep" || b.CreatedAt.IsZero() {
		t.Fatalf("added = %+v, %v", b, err)
	}
	if _, err := e.svc.UpdateBeneficiary(ctx, u, b.ID, "Mum", "cars", ""); !field(err, "category") {
		t.Fatalf("unknown category on edit: %v", err)
	}
	got, err := e.svc.UpdateBeneficiary(ctx, u, b.ID, "Mother", "personal", "")
	if err != nil || got.Nickname != "Mother" || got.Category != "personal" || got.Narration != "" || got.AccountNumber != "1234567890" {
		t.Fatalf("edited = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateBeneficiary(ctx, e.user(t), b.ID, "Mine", "family", ""); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another user's edit: %v", err)
	}
	if list, _ := e.svc.ListBeneficiaries(ctx, u); len(list) != 1 || list[0].Nickname != "Mother" {
		t.Fatalf("list = %+v", list)
	}
}

// FR-11: a retried withdraw (double click, network retry) carries the same
// request ID and moves the money once. Five copies at once still move once.
func TestWithdrawSameRequestMovesOnce(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "savings", Target: ""})
	e.fund(t, w.ID, 500000)
	req := uuid.New()
	first, err := e.svc.Withdraw(ctx, u, w.ID, req, "1000")
	if err != nil || first.BalanceKobo != 400000 {
		t.Fatalf("first = %+v, %v", first, err)
	}
	again, err := e.svc.Withdraw(ctx, u, w.ID, req, "1000")
	if err != nil || again.BalanceKobo != 400000 {
		t.Fatalf("retry = %+v, %v", again, err)
	}
	var wg sync.WaitGroup
	burst := uuid.New()
	for range 5 {
		wg.Go(func() { _, _ = e.svc.Withdraw(ctx, u, w.ID, burst, "1000") })
	}
	wg.Wait()
	if s := e.salary(t, u); s != 200000 {
		t.Fatalf("salary = %d; want two ₦1,000 moves", s)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM journal_entries WHERE reference IN ($1, $2)`,
		"withdraw:"+req.String(), "withdraw:"+burst.String()).Scan(&n); err != nil || n != 2 {
		t.Fatalf("entries = %d, %v", n, err)
	}
	// The same request ID against another wallet or another customer is not theirs.
	other, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Bills", Category: "bills", Target: ""})
	e.fund(t, other.ID, 500000)
	if _, err := e.svc.Withdraw(ctx, u, other.ID, req, "1000"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other wallet: %v", err)
	}
}

func TestGetWalletAndBeneficiary(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, app.WalletInput{Name: "Rent", Category: "rent", Target: "500000"})
	got, err := e.svc.GetWallet(ctx, u, w.ID)
	if err != nil || got.Name != "Rent" || got.Category != "rent" {
		t.Fatalf("wallet = %+v, %v", got, err)
	}
	if _, err := e.svc.GetWallet(ctx, e.user(t), w.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user's wallet: %v", err)
	}
	if _, err := e.svc.GetBeneficiary(ctx, u, uuid.New()); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("unknown beneficiary: %v", err)
	}
}

// FR-26: adding, editing and removing a beneficiary is in the audit log,
// with the account number masked.
func TestBeneficiaryChangesAreAudited(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	b, err := e.svc.AddBeneficiary(ctx, u, app.BeneficiaryInput{BankCode: "044", AccountNumber: "1234567890", Category: "family"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateBeneficiary(ctx, u, b.ID, "Mum", "family", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteBeneficiary(ctx, u, b.ID); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"beneficiary.added", "beneficiary.updated", "beneficiary.removed"} {
		var n, leaks int
		if err := e.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE metadata::text LIKE '%1234567890%') FROM audit_events
			WHERE actor_user_id = $1 AND action = $2 AND target_id = $3`, u, action, b.ID.String()).Scan(&n, &leaks); err != nil {
			t.Fatal(err)
		}
		if n != 1 || leaks != 0 {
			t.Errorf("%s: %d audit rows, %d with the full account number", action, n, leaks)
		}
	}
}
