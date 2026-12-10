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
	if f.WalletsOnly {
		p.WalletsOnly = &f.WalletsOnly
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
		Unallocated: r.Unallocated, ActiveRules: int(r.ActiveRules), UnsplitSalary: r.UnsplitSalary}, err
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

func (s *Store) AdminStats(ctx context.Context) (app.StatsRecord, error) {
	r, err := s.q.AdminStats(ctx)
	if err != nil {
		return app.StatsRecord{}, err
	}
	return app.StatsRecord{Total: int(r.TotalUsers), Verified: int(r.VerifiedUsers), Pending: int(r.PendingUsers), SalaryPaid: r.SalaryPaid, TestPaid: r.TestSalaryPaid}, nil
}

// pattern makes an admin's search text a literal ILIKE substring; nil
// when there is nothing to search for.
func pattern(q string) *string {
	if q == "" {
		return nil
	}
	p := "%" + likeEscaper.Replace(q) + "%"
	return &p
}

func (s *Store) AdminUsers(ctx context.Context, query string, verified *bool, offset int) ([]app.UserRecord, int, error) {
	pat := pattern(query)
	total, err := s.q.AdminUserCount(ctx, reportingdb.AdminUserCountParams{Pattern: pat, Verified: verified})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.AdminUsers(ctx, reportingdb.AdminUsersParams{Pattern: pat, Verified: verified, RowOffset: int32(offset)})
	if err != nil {
		return nil, 0, err
	}
	out := make([]app.UserRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.UserRecord{ID: r.ID, Name: r.Name, Email: r.Email, KycStatus: r.KycStatus, HasAccount: r.HasAccount, Closed: r.Closed,
			CreatedAt: r.CreatedAt, Country: r.Country, IDType: r.IDType, BankName: r.BankName, AccountNumber: r.AccountNumber,
			SalaryDay: int(r.SalaryDay), TotalPaid: r.TotalPaid, LastSalary: r.LastSalary, PaidThisMonth: r.PaidThisMonth})
	}
	return out, int(total), nil
}

func (s *Store) AdminUser(ctx context.Context, id uuid.UUID) (app.UserDetailRecord, error) {
	r, err := s.q.AdminUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.UserDetailRecord{}, app.ErrNotFound
	}
	if err != nil {
		return app.UserDetailRecord{}, err
	}
	return app.UserDetailRecord{
		UserRecord: app.UserRecord{ID: r.ID, Name: r.Name, Email: r.Email, KycStatus: r.KycStatus, HasAccount: r.HasAccount, Closed: r.Closed,
			CreatedAt: r.CreatedAt, Country: r.Country, IDType: r.IDType, BankName: r.BankName, AccountNumber: r.AccountNumber, SalaryDay: int(r.SalaryDay)},
		Phone: r.Phone, AccountName: r.AccountName, IDLast4: r.IDLast4, IdentityPassedAt: r.IdentityPassedAt, SelfiePassedAt: r.SelfiePassedAt,
		Balance: r.Balance,
	}, nil
}

// AdminSalaryPayments counts with a window function, so a page past the
// end comes back empty with a total of 0.
func (s *Store) AdminSalaryPayments(ctx context.Context, q app.SalaryQuery) ([]app.SalaryRecord, int, error) {
	p := reportingdb.AdminSalaryPaymentsParams{UserID: q.UserID, Pattern: pattern(q.Query), FromAt: q.From, ToAt: q.To, RowOffset: int32(q.Offset)}
	if q.SplitStatus != "" {
		p.SplitStatus = &q.SplitStatus
	}
	rows, err := s.q.AdminSalaryPayments(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	out := make([]app.SalaryRecord, 0, len(rows))
	total := 0
	for _, r := range rows {
		total = int(r.Total)
		out = append(out, app.SalaryRecord{ID: r.ID, UserID: r.UserID, Customer: r.Customer, Email: r.Email,
			ProviderReference: r.ProviderReference, SplitStatus: r.SplitStatus, AmountKobo: r.AmountKobo, PaidAt: r.PaidAt})
	}
	return out, total, nil
}

func (s *Store) AdminPayIns(ctx context.Context, limit int) ([]app.PayInRecord, error) {
	rows, err := s.q.AdminPayIns(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]app.PayInRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.PayInRecord{ID: r.ID, UserID: r.UserID, Admin: r.Admin, Customer: r.Customer, Reference: r.Reference,
			Outcome: r.Outcome, AmountKobo: r.AmountKobo, CreatedAt: r.CreatedAt, SalaryPaymentID: r.SalaryPaymentID})
	}
	return out, nil
}

func (s *Store) AdminPayIn(ctx context.Context, id uuid.UUID) (app.PayInRecord, error) {
	r, err := s.q.AdminPayIn(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.PayInRecord{}, app.ErrNotFound
	}
	if err != nil {
		return app.PayInRecord{}, err
	}
	return app.PayInRecord{ID: r.ID, UserID: r.UserID, Admin: r.Admin, Customer: r.Customer, Reference: r.Reference,
		Outcome: r.Outcome, AmountKobo: r.AmountKobo, CreatedAt: r.CreatedAt, SalaryPaymentID: r.SalaryPaymentID,
		ExecutionID: r.ExecutionID, BaseKobo: r.BaseKobo, AvailableKobo: r.AvailableKobo, Allocated: r.AllocatedKobo}, nil
}

func (s *Store) RunLines(ctx context.Context, executionID uuid.UUID) ([]app.RunLineRecord, error) {
	rows, err := s.q.RunLines(ctx, executionID)
	if err != nil {
		return nil, err
	}
	out := make([]app.RunLineRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.RunLineRecord{Priority: int(r.Priority), Destination: r.DestinationLabel, Outcome: r.Outcome,
			Requested: r.RequestedKobo, Allocated: r.AllocatedKobo, TransferStatus: r.TransferStatus})
	}
	return out, nil
}

func (s *Store) ClosureState(ctx context.Context, userID uuid.UUID) (int64, int, error) {
	r, err := s.q.ClosureState(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	return r.Balance, int(r.PendingTransfers), nil
}

func (s *Store) MonthlyCustomers(ctx context.Context, from, to time.Time) ([]app.MonthRecipient, error) {
	rows, err := s.q.MonthlyCustomers(ctx, reportingdb.MonthlyCustomersParams{FromAt: from, ToAt: to})
	if err != nil {
		return nil, err
	}
	out := make([]app.MonthRecipient, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.MonthRecipient{UserID: r.ID, FirstName: r.FirstName, Email: r.Email})
	}
	return out, nil
}

func (s *Store) MonthlyFigures(ctx context.Context, userID uuid.UUID, from, to time.Time) (app.MonthFigures, error) {
	r, err := s.q.MonthlyFigures(ctx, reportingdb.MonthlyFiguresParams{UserID: userID, FromAt: from, ToAt: to})
	if err != nil {
		return app.MonthFigures{}, err
	}
	return app.MonthFigures{SalaryReceived: r.SalaryReceived, ToWallets: r.ToWallets, ToBeneficiaries: r.ToBeneficiaries,
		Skipped: int(r.Skipped), Runs: int(r.Runs)}, nil
}
