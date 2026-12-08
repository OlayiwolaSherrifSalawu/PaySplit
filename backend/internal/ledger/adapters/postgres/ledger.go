// Package postgres writes and reads the ledger. Other contexts call these
// functions with THEIR open transaction, so a business record (a salary
// payment, say) and its ledger entry commit or roll back together.
package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres/ledgerdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
)

// DBTX is a pool or a transaction. Begin on a pool starts a transaction; on
// a transaction it starts a savepoint, so a failed Post (a duplicate
// reference) doesn't poison the caller's transaction.
type DBTX interface {
	ledgerdb.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

var ErrDuplicateReference = errors.New("ledger: an entry with this reference already exists")

// EnsureAccount returns the owner's account of this kind, creating it once.
func EnsureAccount(ctx context.Context, db DBTX, kind string, owner *uuid.UUID) (uuid.UUID, error) {
	return ledgerdb.New(db).EnsureOwnedAccount(ctx, ledgerdb.EnsureOwnedAccountParams{Kind: kind, OwnerID: owner})
}

// FindAccount returns the owner's account, or pgx.ErrNoRows when none exists.
func FindAccount(ctx context.Context, db DBTX, kind string, owner uuid.UUID) (uuid.UUID, error) {
	return ledgerdb.New(db).OwnedAccount(ctx, ledgerdb.OwnedAccountParams{Kind: kind, OwnerID: &owner})
}

// ProviderClearing is the system account money from the provider arrives through.
func ProviderClearing(ctx context.Context, db DBTX) (uuid.UUID, error) {
	return SystemAccount(ctx, db, domain.KindProviderClearing)
}

// SystemAccount returns one of the single, ownerless accounts.
func SystemAccount(ctx context.Context, db DBTX, kind string) (uuid.UUID, error) {
	return ledgerdb.New(db).SystemAccount(ctx, kind)
}

// LockOwnedAccount locks the owner's account row (creating it if needed)
// until the transaction ends. Every operation that spends from it takes
// this lock first, so two of them can't both spend the same balance.
func LockOwnedAccount(ctx context.Context, db DBTX, kind string, owner uuid.UUID) (uuid.UUID, error) {
	id, err := EnsureAccount(ctx, db, kind, &owner)
	if err != nil {
		return uuid.Nil, err
	}
	return id, ledgerdb.New(db).LockAccount(ctx, id)
}

// Post validates the entry, then writes it and its postings atomically.
// The database re-checks the balance rule at commit.
func Post(ctx context.Context, db DBTX, e domain.Entry) (uuid.UUID, error) {
	if err := e.Validate(); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		q := ledgerdb.New(tx)
		var err error
		id, err = q.InsertEntry(ctx, ledgerdb.InsertEntryParams{Reference: e.Reference, Kind: e.Kind, Memo: e.Memo})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "journal_entries_reference_key" {
			return ErrDuplicateReference
		}
		if err != nil {
			return err
		}
		for _, p := range e.Postings {
			if err := q.InsertPosting(ctx, ledgerdb.InsertPostingParams{EntryID: id, AccountID: p.AccountID, Amount: p.Amount}); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// Balance is derived from the postings, never stored.
func Balance(ctx context.Context, db DBTX, account uuid.UUID) (int64, error) {
	return ledgerdb.New(db).Balance(ctx, account)
}
