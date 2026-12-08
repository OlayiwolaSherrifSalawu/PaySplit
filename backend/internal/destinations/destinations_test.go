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
	w, err := e.svc.CreateWallet(ctx, u, "  Rent  ", "500000")
	if err != nil || w.Name != "Rent" || w.TargetKobo == nil || *w.TargetKobo != 50000000 || w.Target != "500,000.00" {
		t.Fatalf("created = %+v, %v", w, err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, "Savings", ""); err != nil {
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
	if _, err := e.svc.CreateWallet(ctx, u, "   ", ""); !field(err, "name") {
		t.Errorf("blank name: %v", err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, "This wallet name is far too long to be useful ok", ""); !field(err, "name") {
		t.Errorf("long name: %v", err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, "Rent", "1.234"); !field(err, "target") {
		t.Errorf("bad target: %v", err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, "Rent", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateWallet(ctx, u, "rent", ""); !field(err, "name") {
		t.Errorf("duplicate name (any case): %v", err)
	}
}

func TestWalletLimit(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	for i := range app.MaxWallets {
		if _, err := e.svc.CreateWallet(ctx, u, "W"+string(rune('a'+i)), ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.CreateWallet(ctx, u, "One more", ""); !field(err, "name") {
		t.Fatalf("11th wallet: %v", err)
	}
}

func TestWalletUpdate(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, "Rent", "500000")
	got, err := e.svc.UpdateWallet(ctx, u, w.ID, "House rent", "")
	if err != nil || got.Name != "House rent" || got.TargetKobo != nil {
		t.Fatalf("updated = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateWallet(ctx, e.user(t), w.ID, "Mine now", ""); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another user's wallet: %v", err)
	}
}

func TestArchiveWallet(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	empty, _ := e.svc.CreateWallet(ctx, u, "Empty", "")
	funded, _ := e.svc.CreateWallet(ctx, u, "Funded", "")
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
	if _, err := e.svc.CreateWallet(ctx, u, "Empty", ""); err != nil {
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
	b, err := e.svc.AddBeneficiary(ctx, u, "044", "1234567890")
	if err != nil || b.AccountName != "Ahamad Musa" || b.BankName != "Access Bank" || b.AccountNumber != "1234567890" {
		t.Fatalf("added = %+v, %v", b, err)
	}
	if _, err := e.svc.AddBeneficiary(ctx, u, "044", "1234567890"); !errors.Is(err, app.ErrBeneficiaryExists) {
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
		if _, err := e.svc.AddBeneficiary(ctx, u, "044", n); !field(err, "accountNumber") {
			t.Errorf("number %q: %v", n, err)
		}
	}
	if _, err := e.svc.AddBeneficiary(ctx, u, "999", "1234567890"); !field(err, "bankCode") {
		t.Errorf("unknown bank: %v", err)
	}
	if _, err := e.svc.AddBeneficiary(ctx, u, "058", "0000000000"); !field(err, "accountNumber") {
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
	w, _ := e.svc.CreateWallet(ctx, u, "Rent", "")
	e.fund(t, w.ID, 500000)
	got, err := e.svc.Withdraw(ctx, u, w.ID, "2000")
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
	w, _ := e.svc.CreateWallet(ctx, u, "Rent", "")
	e.fund(t, w.ID, 500000)
	for _, amount := range []string{"0", "abc", "5000.01"} {
		if _, err := e.svc.Withdraw(ctx, u, w.ID, amount); !field(err, "amount") {
			t.Errorf("%q: err = %v", amount, err)
		}
	}
	if _, err := e.svc.Withdraw(ctx, e.user(t), w.ID, "10"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
}

// Five withdrawals of ₦2,000 at once from ₦5,000: the locks let two
// through and refuse the rest, so the wallet never goes below zero.
func TestConcurrentWithdrawsCannotOverdraw(t *testing.T) {
	e := newEnv(t)
	u := e.user(t)
	ctx := context.Background()
	w, _ := e.svc.CreateWallet(ctx, u, "Rent", "")
	e.fund(t, w.ID, 500000)
	var wg sync.WaitGroup
	var ok atomic.Int32
	for range 5 {
		wg.Go(func() {
			if _, err := e.svc.Withdraw(ctx, u, w.ID, "2000"); err == nil {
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
	w, _ := e.svc.CreateWallet(ctx, u, "Rent", "")
	b, err := e.svc.AddBeneficiary(ctx, u, "044", "1234567890")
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
