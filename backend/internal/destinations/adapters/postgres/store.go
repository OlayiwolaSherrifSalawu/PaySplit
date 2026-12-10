// Package postgres implements the destinations Store. Each new wallet gets
// its ledger account in the same transaction.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/postgres/destinationsdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/app"
	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/audit"
)

type Store struct {
	*tx
	pool *pgxpool.Pool
}

var _ app.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{tx: &tx{q: destinationsdb.New(pool), db: pool}, pool: pool}
}

func (s *Store) InTx(ctx context.Context, fn func(app.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(t pgx.Tx) error {
		return fn(&tx{q: destinationsdb.New(t), db: t})
	})
}

type tx struct {
	q  *destinationsdb.Queries
	db ledgerpg.DBTX
}

func uniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNotFound
	}
	return err
}

func (t *tx) ListWallets(ctx context.Context, userID uuid.UUID) ([]app.Wallet, error) {
	rows, err := t.q.ListWallets(ctx, userID)
	out := make([]app.Wallet, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.Wallet{ID: r.ID, Name: r.Name, Category: r.Category, Description: r.Description,
			TargetKobo: r.TargetKobo, BalanceKobo: r.BalanceKobo, CreatedAt: r.CreatedAt})
	}
	return out, err
}

func (t *tx) ListBeneficiaries(ctx context.Context, userID uuid.UUID) ([]app.Beneficiary, error) {
	rows, err := t.q.ListBeneficiaries(ctx, userID)
	out := make([]app.Beneficiary, 0, len(rows))
	for _, r := range rows {
		out = append(out, beneficiary(r.ID, r.BankCode, r.BankName, r.AccountNumber, r.AccountName, r.Nickname, r.Category, r.Narration, r.CreatedAt))
	}
	return out, err
}

func (t *tx) LockUser(ctx context.Context, userID uuid.UUID) error {
	return t.q.LockUserDestinations(ctx, userID.String())
}

func (t *tx) CountWallets(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := t.q.CountActiveWallets(ctx, userID)
	return int(n), err
}

func beneficiary(id uuid.UUID, code, bank, number, name, nickname, category, narration string, created time.Time) app.Beneficiary {
	return app.Beneficiary{ID: id, BankCode: code, BankName: bank, AccountNumber: number, AccountName: name,
		Nickname: nickname, Category: category, Narration: narration, CreatedAt: created}
}

func (t *tx) InsertWallet(ctx context.Context, userID uuid.UUID, w app.Wallet) (app.Wallet, error) {
	r, err := t.q.InsertWallet(ctx, destinationsdb.InsertWalletParams{UserID: userID, Name: w.Name, TargetKobo: w.TargetKobo,
		Category: w.Category, Description: w.Description})
	if uniqueViolation(err, "wallets_user_name_key") {
		return app.Wallet{}, app.ErrNameTaken
	}
	if err != nil {
		return app.Wallet{}, err
	}
	if _, err := ledgerpg.EnsureAccount(ctx, t.db, ledger.KindWallet, &r.ID); err != nil {
		return app.Wallet{}, err
	}
	return app.Wallet{ID: r.ID, Name: r.Name, Category: r.Category, Description: r.Description, TargetKobo: r.TargetKobo, CreatedAt: r.CreatedAt}, nil
}

func (t *tx) WalletForUpdate(ctx context.Context, userID, id uuid.UUID) (app.Wallet, error) {
	r, err := t.q.GetWalletForUpdate(ctx, destinationsdb.GetWalletForUpdateParams{ID: id, UserID: userID})
	if err != nil {
		return app.Wallet{}, notFound(err)
	}
	w := app.Wallet{ID: r.ID, Name: r.Name, Category: r.Category, Description: r.Description, TargetKobo: r.TargetKobo, CreatedAt: r.CreatedAt}
	acct, err := ledgerpg.FindAccount(ctx, t.db, ledger.KindWallet, id)
	if err != nil {
		return app.Wallet{}, err
	}
	w.BalanceKobo, err = ledgerpg.Balance(ctx, t.db, acct)
	return w, err
}

func (t *tx) UpdateWallet(ctx context.Context, userID, id uuid.UUID, w app.Wallet) (app.Wallet, error) {
	r, err := t.q.UpdateWallet(ctx, destinationsdb.UpdateWalletParams{ID: id, UserID: userID, Name: w.Name, TargetKobo: w.TargetKobo,
		Category: w.Category, Description: w.Description})
	if uniqueViolation(err, "wallets_user_name_key") {
		return app.Wallet{}, app.ErrNameTaken
	}
	return app.Wallet{ID: r.ID, Name: r.Name, Category: r.Category, Description: r.Description, TargetKobo: r.TargetKobo, CreatedAt: r.CreatedAt}, notFound(err)
}

func (t *tx) ArchiveWallet(ctx context.Context, userID, id uuid.UUID, now time.Time) error {
	return t.q.ArchiveWallet(ctx, destinationsdb.ArchiveWalletParams{ID: id, UserID: userID, ArchivedAt: &now})
}

func (t *tx) CountBeneficiaries(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := t.q.CountActiveBeneficiaries(ctx, userID)
	return int(n), err
}

func (t *tx) InsertBeneficiary(ctx context.Context, userID uuid.UUID, b app.Beneficiary) (app.Beneficiary, error) {
	r, err := t.q.InsertBeneficiary(ctx, destinationsdb.InsertBeneficiaryParams{UserID: userID, BankCode: b.BankCode,
		BankName: b.BankName, AccountNumber: b.AccountNumber, AccountName: b.AccountName,
		Nickname: b.Nickname, Category: b.Category, Narration: b.Narration})
	if uniqueViolation(err, "beneficiaries_user_account_key") {
		return app.Beneficiary{}, app.ErrBeneficiaryExists
	}
	return beneficiary(r.ID, r.BankCode, r.BankName, r.AccountNumber, r.AccountName, r.Nickname, r.Category, r.Narration, r.CreatedAt), err
}

func (t *tx) UpdateBeneficiary(ctx context.Context, userID, id uuid.UUID, nickname, category, narration string) (app.Beneficiary, error) {
	r, err := t.q.UpdateBeneficiary(ctx, destinationsdb.UpdateBeneficiaryParams{ID: id, UserID: userID,
		Nickname: nickname, Category: category, Narration: narration})
	if err != nil {
		return app.Beneficiary{}, notFound(err)
	}
	return beneficiary(r.ID, r.BankCode, r.BankName, r.AccountNumber, r.AccountName, r.Nickname, r.Category, r.Narration, r.CreatedAt), nil
}

func (t *tx) ArchiveBeneficiary(ctx context.Context, userID, id uuid.UUID, now time.Time) error {
	n, err := t.q.ArchiveBeneficiary(ctx, destinationsdb.ArchiveBeneficiaryParams{ID: id, UserID: userID, ArchivedAt: &now})
	if err == nil && n == 0 {
		return app.ErrNotFound
	}
	return err
}

func (t *tx) Audit(ctx context.Context, userID uuid.UUID, action string, beneficiaryID uuid.UUID, metadata map[string]any) error {
	return audit.Customer(ctx, t.db, userID, action, "beneficiary", beneficiaryID, metadata)
}

func (t *tx) LockSalary(ctx context.Context, userID uuid.UUID) error {
	_, err := ledgerpg.LockOwnedAccount(ctx, t.db, ledger.KindSalary, userID)
	return err
}

func (t *tx) WithdrawnFrom(ctx context.Context, requestID uuid.UUID) (uuid.UUID, bool, error) {
	id, err := t.q.WithdrawWallet(ctx, "withdraw:"+requestID.String())
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

func (t *tx) MoveToSalary(ctx context.Context, userID, walletID, requestID uuid.UUID, amount int64) error {
	wallet, err := ledgerpg.FindAccount(ctx, t.db, ledger.KindWallet, walletID)
	if err != nil {
		return err
	}
	salary, err := ledgerpg.FindAccount(ctx, t.db, ledger.KindSalary, userID)
	if err != nil {
		return err
	}
	_, err = ledgerpg.Post(ctx, t.db, ledger.Entry{Reference: "withdraw:" + requestID.String(), Kind: "wallet_withdraw",
		Memo: "Wallet to salary", Postings: []ledger.Posting{{AccountID: wallet, Amount: -amount}, {AccountID: salary, Amount: amount}}})
	return err
}
