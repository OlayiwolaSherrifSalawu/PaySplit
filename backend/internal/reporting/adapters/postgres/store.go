// Package postgres is the reporting store: read-only queries over the
// ledger, split, transfer and salary tables.
package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/postgres/reportingdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
)

type Store struct{ q *reportingdb.Queries }

var _ app.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store { return &Store{q: reportingdb.New(pool)} }

func (s *Store) Transactions(ctx context.Context, userID uuid.UUID, f app.TxFilter, after *app.Cursor, limit int) ([]app.TxRecord, error) {
	p := reportingdb.TransactionsParams{UserID: userID, WalletID: f.WalletID, BeneficiaryID: f.BeneficiaryID,
		FromAt: f.From, ToAt: f.To, RowLimit: int32(limit)}
	if f.Type != "" {
		k := app.EntryKind(f.Type)
		p.Kind = &k
	}
	if f.Status != "" {
		p.Status = &f.Status
	}
	if f.Query != "" {
		pat := "%" + likeEscaper.Replace(f.Query) + "%"
		p.Pattern = &pat
	}
	if after != nil {
		p.AfterAt, p.AfterID = &after.CreatedAt, &after.ID
	}
	rows, err := s.q.Transactions(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]app.TxRecord, len(rows))
	for i, r := range rows {
		out[i] = record(r)
	}
	return out, nil
}

func (s *Store) Transaction(ctx context.Context, userID, entryID uuid.UUID) (app.TxRecord, error) {
	rows, err := s.q.Transactions(ctx, reportingdb.TransactionsParams{UserID: userID, EntryID: &entryID, RowLimit: 1})
	if err != nil {
		return app.TxRecord{}, err
	}
	if len(rows) == 0 {
		return app.TxRecord{}, app.ErrNotFound
	}
	return record(rows[0]), nil
}

// likeEscaper makes the customer's search text literal: % and _ are
// wildcards in ILIKE, and backslash is its escape character.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func record(r reportingdb.TransactionsRow) app.TxRecord {
	return app.TxRecord{EntryID: r.ID, EntryReference: r.EntryReference, Kind: r.Kind, CreatedAt: r.CreatedAt,
		AmountKobo: r.AmountKobo, Status: r.Status, Description: r.Description, WalletID: r.WalletID,
		WalletName: r.WalletName, LineLabel: r.LineLabel, ExecutionID: r.ExecutionID, RuleID: r.RuleID,
		Trigger: r.RunTrigger, TransferID: r.TransferID, TransferRef: r.TransferReference, AccountName: r.AccountName,
		BankName: r.BankName, AccountNumber: r.AccountNumber, FailureReason: r.FailureReason,
		TransferProvider: r.TransferProviderReference, SalaryProvider: r.SalaryProviderReference,
		Attempts: int(r.Attempts), LastAttemptAt: r.LastAttemptAt}
}

func (s *Store) StatementData(ctx context.Context, userID uuid.UUID, from, to time.Time) (int64, []app.StatementLine, error) {
	opening, err := s.q.StatementOpening(ctx, reportingdb.StatementOpeningParams{UserID: userID, FromAt: from})
	if err != nil {
		return 0, nil, err
	}
	rows, err := s.q.StatementLines(ctx, reportingdb.StatementLinesParams{UserID: userID, FromAt: from, ToAt: to})
	if err != nil {
		return 0, nil, err
	}
	lines := make([]app.StatementLine, len(rows))
	for i, r := range rows {
		lines[i] = app.StatementLine{Date: r.CreatedAt, Reference: r.Reference, Account: r.Account, Description: r.Description}
		if r.Amount > 0 {
			lines[i].InKobo = r.Amount
		} else {
			lines[i].OutKobo = -r.Amount
		}
	}
	return opening, lines, nil
}

func (s *Store) CustomerName(ctx context.Context, userID uuid.UUID) (string, error) {
	name, err := s.q.CustomerName(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", app.ErrNotFound
	}
	return name, err
}

func (s *Store) Dashboard(ctx context.Context, userID uuid.UUID, start, end time.Time) (app.Figures, error) {
	r, err := s.q.DashboardFigures(ctx, reportingdb.DashboardFiguresParams{UserID: userID, MonthStart: start, MonthEnd: end})
	return app.Figures{SalaryReceived: r.SalaryReceived, Allocated: r.Allocated, WalletTotal: r.WalletTotal,
		Unallocated: r.Unallocated, ActiveRules: int(r.ActiveRules)}, err
}

func (s *Store) WalletActivity(ctx context.Context, userID, walletID uuid.UUID) (int64, int64, error) {
	r, err := s.q.WalletActivity(ctx, reportingdb.WalletActivityParams{UserID: userID, WalletID: walletID})
	if err != nil {
		return 0, 0, err
	}
	if !r.Owned {
		return 0, 0, app.ErrNotFound
	}
	return r.Allocated, r.MovedBack, nil
}

func (s *Store) BeneficiaryActivity(ctx context.Context, userID, beneficiaryID uuid.UUID) (int64, int64, error) {
	r, err := s.q.BeneficiaryActivity(ctx, reportingdb.BeneficiaryActivityParams{UserID: userID, BeneficiaryID: beneficiaryID})
	if err != nil {
		return 0, 0, err
	}
	if !r.Owned {
		return 0, 0, app.ErrNotFound
	}
	return r.Sent, r.Pending, nil
}
