// Package postgres implements the payments app's Store with sqlc queries,
// and posts to the ledger through the ledger context's adapter on the same
// transaction.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres/paymentsdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs"
)

type Store struct {
	*tx
	pool *pgxpool.Pool
}

var _ app.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{tx: &tx{q: paymentsdb.New(pool), db: pool}, pool: pool}
}

func (s *Store) InTx(ctx context.Context, fn func(app.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(t pgx.Tx) error {
		return fn(&tx{q: paymentsdb.New(t), db: t})
	})
}

type tx struct {
	q  *paymentsdb.Queries
	db ledgerpg.DBTX
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNotFound
	}
	return err
}

func (t *tx) SalaryDay(ctx context.Context, userID uuid.UUID) (int, error) {
	day, err := t.q.GetSalaryDay(ctx, userID)
	return int(day), notFound(err)
}

func (t *tx) SetSalaryDay(ctx context.Context, userID uuid.UUID, day int, now time.Time) error {
	return t.q.UpsertSalaryDay(ctx, paymentsdb.UpsertSalaryDayParams{UserID: userID, Day: int32(day), UpdatedAt: now})
}

func (t *tx) VirtualAccount(ctx context.Context, userID uuid.UUID) (app.VirtualAccount, error) {
	r, err := t.q.GetVirtualAccount(ctx, userID)
	return app.VirtualAccount{Provider: r.Provider, Reference: r.AccountReference, BankName: r.BankName,
		BankCode: r.BankCode, AccountNumber: r.AccountNumber, AccountName: r.AccountName}, notFound(err)
}

func (t *tx) VirtualAccountByRef(ctx context.Context, ref string) (app.VirtualAccount, app.Customer, error) {
	r, err := t.q.GetVirtualAccountByRef(ctx, ref)
	return app.VirtualAccount{Provider: r.Provider, Reference: r.AccountReference, BankName: r.BankName,
			BankCode: r.BankCode, AccountNumber: r.AccountNumber, AccountName: r.AccountName},
		app.Customer{UserID: r.UserID, FirstName: r.FirstName, Email: r.Email}, notFound(err)
}

func (t *tx) SaveVirtualAccount(ctx context.Context, userID uuid.UUID, va app.VirtualAccount, now time.Time) error {
	return t.q.InsertVirtualAccount(ctx, paymentsdb.InsertVirtualAccountParams{UserID: userID, Provider: va.Provider,
		AccountReference: va.Reference, BankName: va.BankName, BankCode: va.BankCode, AccountNumber: va.AccountNumber,
		AccountName: va.AccountName, CreatedAt: now})
}

func (t *tx) RecentSalaryPayments(ctx context.Context, userID uuid.UUID, limit int) ([]app.SalaryPayment, error) {
	rows, err := t.q.RecentSalaryPayments(ctx, paymentsdb.RecentSalaryPaymentsParams{UserID: userID, Limit: int32(limit)})
	out := make([]app.SalaryPayment, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.SalaryPayment{UserID: userID, Reference: r.ProviderReference, AmountKobo: r.AmountKobo, PaidAt: r.PaidAt})
	}
	return out, err
}

func (t *tx) SalaryAccountID(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	return ledgerpg.EnsureAccount(ctx, t.db, ledger.KindSalary, &userID)
}

func (t *tx) LockSalary(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	return ledgerpg.LockOwnedAccount(ctx, t.db, ledger.KindSalary, userID)
}

func (t *tx) UserClosed(ctx context.Context, userID uuid.UUID) (bool, error) {
	closed, err := t.q.UserClosed(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, app.ErrNotFound
	}
	return closed, err
}

func (t *tx) ClearingAccountID(ctx context.Context) (uuid.UUID, error) {
	return ledgerpg.ProviderClearing(ctx, t.db)
}

func (t *tx) Post(ctx context.Context, e ledger.Entry) (uuid.UUID, error) {
	id, err := ledgerpg.Post(ctx, t.db, e)
	if errors.Is(err, ledgerpg.ErrDuplicateReference) {
		return uuid.Nil, app.ErrDuplicateEntry
	}
	return id, err
}

func (t *tx) InsertSalaryPayment(ctx context.Context, p app.SalaryPayment) (uuid.UUID, error) {
	return t.q.InsertSalaryPayment(ctx, paymentsdb.InsertSalaryPaymentParams{UserID: p.UserID, Provider: p.Provider,
		ProviderReference: p.Reference, AmountKobo: p.AmountKobo, PaidAt: p.PaidAt, EntryID: p.EntryID})
}

// SalaryBalance is 0 until the customer's ledger account exists.
func (t *tx) SalaryBalance(ctx context.Context, userID uuid.UUID) (int64, error) {
	acct, err := ledgerpg.FindAccount(ctx, t.db, ledger.KindSalary, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return ledgerpg.Balance(ctx, t.db, acct)
}

func (t *tx) Enqueue(ctx context.Context, kind string, payload any) error {
	return jobs.Enqueue(ctx, t.db, kind, payload)
}

func transfer(r paymentsdb.GetTransferRow) app.Transfer {
	return app.Transfer{ID: r.ID, UserID: r.UserID, Reference: r.Reference, AmountKobo: r.AmountKobo, BankCode: r.BankCode,
		BankName: r.BankName, AccountNumber: r.AccountNumber, AccountName: r.AccountName, Status: app.PayoutStatus(r.Status),
		CreatedAt: r.CreatedAt, Narration: r.Narration, FirstName: r.FirstName, Email: r.Email}
}

func (t *tx) Transfer(ctx context.Context, id uuid.UUID) (app.Transfer, error) {
	r, err := t.q.GetTransfer(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Transfer{}, app.ErrNotFound
	}
	return transfer(r), err
}

func (t *tx) LockTransfer(ctx context.Context, reference string) (app.Transfer, error) {
	r, err := t.q.LockTransferByReference(ctx, reference)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Transfer{}, app.ErrNotFound
	}
	return transfer(paymentsdb.GetTransferRow(r)), err
}

func (t *tx) SetTransferStatus(ctx context.Context, id uuid.UUID, status app.PayoutStatus, reason, providerRef string) error {
	return t.q.SetTransferStatus(ctx, paymentsdb.SetTransferStatusParams{ID: id, Status: string(status),
		FailureReason: reason, ProviderReference: providerRef})
}

func (t *tx) LedgerAccountID(ctx context.Context, kind string, userID uuid.UUID) (uuid.UUID, error) {
	if kind == ledger.KindSalary {
		return ledgerpg.EnsureAccount(ctx, t.db, kind, &userID)
	}
	return ledgerpg.SystemAccount(ctx, t.db, kind)
}

func (t *tx) EnqueueAt(ctx context.Context, kind string, payload any, runAt time.Time) error {
	return jobs.EnqueueAt(ctx, t.db, kind, payload, runAt)
}

func (s *Store) ProvisionFailed(ctx context.Context, userID uuid.UUID) (bool, error) {
	return jobs.UserJobDead(ctx, s.db, app.KindProvisionAccount, userID.String())
}

func (s *Store) RetryProvision(ctx context.Context, userID uuid.UUID) error {
	return jobs.ReviveUserJob(ctx, s.db, app.KindProvisionAccount, userID.String())
}

func (s *Store) RecordAttempt(ctx context.Context, id uuid.UUID, at time.Time) error {
	return s.q.RecordAttempt(ctx, paymentsdb.RecordAttemptParams{ID: id, LastAttemptAt: &at})
}

func (s *Store) RecordPayIn(ctx context.Context, adminID, userID uuid.UUID, amountKobo int64, reference string, outcome app.Outcome) (uuid.UUID, error) {
	return s.q.InsertPayIn(ctx, paymentsdb.InsertPayInParams{AdminID: adminID, UserID: userID, AmountKobo: amountKobo, Reference: reference, Outcome: string(outcome)})
}

func (s *Store) RecordAttemptError(ctx context.Context, id uuid.UUID, summary string) error {
	return s.q.RecordAttemptError(ctx, paymentsdb.RecordAttemptErrorParams{ID: id, LastError: summary})
}
