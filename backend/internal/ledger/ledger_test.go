// Integration tests: the database itself refuses an unbalanced entry and any
// change to history, even when Go's checks are bypassed.
package ledger_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

func newUser(t *testing.T, db postgres.DBTX) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := db.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash) VALUES ('Ada','Obi',$1,'x') RETURNING id`,
		dbtest.UniqueEmail(t)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPostAndBalance(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	user := newUser(t, pool)
	salary, err := postgres.EnsureAccount(ctx, pool, domain.KindSalary, &user)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := postgres.EnsureAccount(ctx, pool, domain.KindSalary, &user)
	if again != salary {
		t.Fatalf("EnsureAccount made a second salary account")
	}
	clearing, err := postgres.ProviderClearing(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	for i, amt := range []int64{500000, 250050} {
		_, err := postgres.Post(ctx, pool, domain.Entry{Reference: "test:" + uuid.NewString(), Kind: "salary_in",
			Postings: []domain.Posting{{AccountID: clearing, Amount: -amt}, {AccountID: salary, Amount: amt}}})
		if err != nil {
			t.Fatalf("post %d: %v", i, err)
		}
	}
	if bal, err := postgres.Balance(ctx, pool, salary); err != nil || bal != 750050 {
		t.Fatalf("Balance = %d, %v; want 750050", bal, err)
	}
}

func TestPostRejectsInvalidEntryBeforeWriting(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := postgres.Post(context.Background(), pool, domain.Entry{Reference: "x", Kind: "k"})
	if !errors.Is(err, domain.ErrTooFewPostings) {
		t.Fatalf("err = %v", err)
	}
}

func TestDuplicateReference(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	user := newUser(t, pool)
	salary, _ := postgres.EnsureAccount(ctx, pool, domain.KindSalary, &user)
	clearing, _ := postgres.ProviderClearing(ctx, pool)
	e := domain.Entry{Reference: "dup:" + uuid.NewString(), Kind: "salary_in",
		Postings: []domain.Posting{{AccountID: clearing, Amount: -100}, {AccountID: salary, Amount: 100}}}
	if _, err := postgres.Post(ctx, pool, e); err != nil {
		t.Fatal(err)
	}
	if _, err := postgres.Post(ctx, pool, e); !errors.Is(err, postgres.ErrDuplicateReference) {
		t.Fatalf("second post err = %v; want ErrDuplicateReference", err)
	}
	if bal, _ := postgres.Balance(ctx, pool, salary); bal != 100 {
		t.Fatalf("balance = %d; want 100", bal)
	}
}

// Raw SQL skips Entry.Validate: the deferred trigger must still refuse the
// unbalanced entry when the transaction commits.
func TestUnbalancedRejectedByDatabase(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	user := newUser(t, pool)
	salary, _ := postgres.EnsureAccount(ctx, pool, domain.KindSalary, &user)
	clearing, _ := postgres.ProviderClearing(ctx, pool)

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var entry uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO journal_entries (reference, kind) VALUES ($1, 'k') RETURNING id`,
			"raw:"+uuid.NewString()).Scan(&entry); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO postings (entry_id, account_id, amount) VALUES ($1,$2,-100), ($1,$3,99)`,
			entry, clearing, salary)
		return err
	})
	if err == nil {
		t.Fatal("unbalanced entry committed")
	}
	if bal, _ := postgres.Balance(ctx, pool, salary); bal != 0 {
		t.Fatalf("balance = %d after a refused entry", bal)
	}

	// An entry with a single posting is refused too.
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var entry uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO journal_entries (reference, kind) VALUES ($1, 'k') RETURNING id`,
			"raw:"+uuid.NewString()).Scan(&entry); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO postings (entry_id, account_id, amount) VALUES ($1,$2,100)`, entry, salary)
		return err
	})
	if err == nil {
		t.Fatal("one-posting entry committed")
	}
}

func TestLedgerAppendOnly(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	user := newUser(t, pool)
	salary, _ := postgres.EnsureAccount(ctx, pool, domain.KindSalary, &user)
	clearing, _ := postgres.ProviderClearing(ctx, pool)
	entry, err := postgres.Post(ctx, pool, domain.Entry{Reference: "ao:" + uuid.NewString(), Kind: "salary_in",
		Postings: []domain.Posting{{AccountID: clearing, Amount: -100}, {AccountID: salary, Amount: 100}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`UPDATE postings SET amount = 1000000 WHERE entry_id = $1`,
		`DELETE FROM postings WHERE entry_id = $1`,
		`UPDATE journal_entries SET memo = 'edited' WHERE id = $1`,
		`DELETE FROM journal_entries WHERE id = $1`,
	} {
		if _, err := pool.Exec(ctx, q, entry); err == nil {
			t.Errorf("%s: succeeded", q)
		}
	}
	if bal, _ := postgres.Balance(ctx, pool, salary); bal != 100 {
		t.Fatalf("balance = %d; want 100", bal)
	}
}

func TestTransferSystemAccounts(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	user := newUser(t, pool)
	salary, _ := postgres.EnsureAccount(ctx, pool, domain.KindSalary, &user)
	inFlight, err := postgres.SystemAccount(ctx, pool, domain.KindTransfersInFlight)
	if err != nil {
		t.Fatal(err)
	}
	payouts, err := postgres.SystemAccount(ctx, pool, domain.KindExternalPayouts)
	if err != nil || payouts == inFlight {
		t.Fatalf("payouts account: %v", err)
	}
	clearing, _ := postgres.ProviderClearing(ctx, pool)
	for _, e := range []domain.Entry{
		{Reference: "t:" + uuid.NewString(), Kind: "salary_in", Postings: []domain.Posting{{AccountID: clearing, Amount: -1000}, {AccountID: salary, Amount: 1000}}},
		{Reference: "t:" + uuid.NewString(), Kind: "transfer_out", Postings: []domain.Posting{{AccountID: salary, Amount: -600}, {AccountID: inFlight, Amount: 600}}},
		{Reference: "t:" + uuid.NewString(), Kind: "transfer_done", Postings: []domain.Posting{{AccountID: inFlight, Amount: -600}, {AccountID: payouts, Amount: 600}}},
	} {
		if _, err := postgres.Post(ctx, pool, e); err != nil {
			t.Fatal(err)
		}
	}
	if bal, _ := postgres.Balance(ctx, pool, salary); bal != 400 {
		t.Fatalf("salary = %d", bal)
	}
	// System accounts have no owner; a customer can't own one.
	if _, err := postgres.EnsureAccount(ctx, pool, domain.KindTransfersInFlight, &user); err == nil {
		t.Fatal("a customer-owned in-flight account was created")
	}
}
