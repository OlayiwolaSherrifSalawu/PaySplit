// Package postgres implements the splitting Store. A run's ledger entries,
// split lines, transfer rows and queued jobs all commit in one transaction.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/audit"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/adapters/postgres/splittingdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/domain"
)

type Store struct {
	*tx
	pool *pgxpool.Pool
}

var (
	_ app.Store = (*Store)(nil)
	_ app.Tx    = (*tx)(nil)
)

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{tx: &tx{q: splittingdb.New(pool), db: pool}, pool: pool}
}

func (s *Store) InTx(ctx context.Context, fn func(app.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(t pgx.Tx) error {
		return fn(&tx{q: splittingdb.New(t), db: t})
	})
}

type tx struct {
	q  *splittingdb.Queries
	db ledgerpg.DBTX
}

func uniqueViolation(err error, constraints ...string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	for _, c := range constraints {
		if pgErr.ConstraintName == c {
			return true
		}
	}
	return false
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNotFound
	}
	return err
}

func (t *tx) rules(ctx context.Context, userID uuid.UUID, activeOnly bool, id *uuid.UUID) ([]app.Rule, error) {
	rows, err := t.q.ListRules(ctx, splittingdb.ListRulesParams{UserID: userID, ActiveOnly: activeOnly, RuleID: id})
	if err != nil {
		return nil, err
	}
	out := make([]app.Rule, 0, len(rows))
	for _, r := range rows {
		rule := app.Rule{ID: r.ID, Name: r.Name, Label: r.Label, DestinationActive: r.DestinationActive, DestinationCategory: r.DestinationCategory, Kind: domain.AmountKind(r.AmountKind),
			Priority: int(r.Priority), Status: r.Status, CreatedAt: r.CreatedAt,
			Bank: app.BankAccount{Code: r.BankCode, Name: r.BankName, Number: r.AccountNumber, AccountName: r.AccountName, Narration: r.Narration}}
		if r.WalletID != nil {
			rule.DestinationType, rule.DestinationID = app.DestWallet, *r.WalletID
		} else if r.BeneficiaryID != nil {
			rule.DestinationType, rule.DestinationID = app.DestBeneficiary, *r.BeneficiaryID
		}
		if r.AmountKobo != nil {
			rule.AmountKobo = *r.AmountKobo
		}
		if r.PercentBps != nil {
			rule.PercentBps = *r.PercentBps
		}
		out = append(out, rule)
	}
	return out, nil
}

func (t *tx) Rules(ctx context.Context, userID uuid.UUID, activeOnly bool) ([]app.Rule, error) {
	return t.rules(ctx, userID, activeOnly, nil)
}

func (t *tx) Rule(ctx context.Context, userID, id uuid.UUID) (app.Rule, error) {
	rules, err := t.rules(ctx, userID, false, &id)
	if err != nil {
		return app.Rule{}, err
	}
	if len(rules) == 0 {
		return app.Rule{}, app.ErrNotFound
	}
	return rules[0], nil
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

func (t *tx) UnsplitPayments(ctx context.Context, userID uuid.UUID) ([]app.SalaryPayment, error) {
	rows, err := t.q.UnsplitPayments(ctx, userID)
	out := make([]app.SalaryPayment, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.SalaryPayment{ID: r.ID, AmountKobo: r.AmountKobo})
	}
	return out, err
}

func (t *tx) MarkSplit(ctx context.Context, executionID uuid.UUID, payments []uuid.UUID) error {
	return t.q.MarkPaymentsSplit(ctx, splittingdb.MarkPaymentsSplitParams{PaymentIds: payments, ExecutionID: executionID})
}

func (t *tx) RecentExecutions(ctx context.Context, userID uuid.UUID, limit int) ([]app.Execution, error) {
	rows, err := t.q.RecentExecutions(ctx, splittingdb.RecentExecutionsParams{UserID: userID, Limit: int32(limit)})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	out := make([]app.Execution, len(rows))
	for i, r := range rows {
		out[i] = app.Execution{ID: r.ID, UserID: userID, Trigger: r.Trigger, BaseKobo: r.BaseKobo,
			AvailableKobo: r.AvailableKobo, Allocated: r.AllocatedKobo, CreatedAt: r.CreatedAt}
	}
	return out, t.withLines(ctx, out)
}

func (t *tx) ExecutionByRequest(ctx context.Context, userID, requestID uuid.UUID) (app.Execution, error) {
	r, err := t.q.ExecutionByRequest(ctx, splittingdb.ExecutionByRequestParams{UserID: userID, RequestID: &requestID})
	if err != nil {
		return app.Execution{}, notFound(err)
	}
	out := []app.Execution{{ID: r.ID, UserID: userID, Trigger: r.Trigger, RequestID: &requestID, BaseKobo: r.BaseKobo,
		AvailableKobo: r.AvailableKobo, Allocated: r.AllocatedKobo, CreatedAt: r.CreatedAt}}
	return out[0], t.withLines(ctx, out)
}

// withLines loads every execution's lines in one query.
func (t *tx) withLines(ctx context.Context, execs []app.Execution) error {
	ids := make([]uuid.UUID, 0, len(execs))
	byID := make(map[uuid.UUID]*app.Execution, len(execs))
	for i := range execs {
		ids = append(ids, execs[i].ID)
		byID[execs[i].ID] = &execs[i]
	}
	lines, err := t.q.LinesOf(ctx, ids)
	if err != nil {
		return err
	}
	for _, l := range lines {
		e := byID[l.ExecutionID]
		e.Lines = append(e.Lines, app.LineRecord{Position: int(l.Position), Priority: int(l.Priority), RuleID: l.RuleID, DestinationType: l.DestinationKind,
			Label: l.DestinationLabel, Requested: l.RequestedKobo, Allocated: l.AllocatedKobo,
			Outcome: domain.Outcome(l.Outcome), EntryID: l.EntryID, TransferStatus: l.TransferStatus})
	}
	return nil
}

func (t *tx) Destination(ctx context.Context, userID uuid.UUID, typ string, id uuid.UUID) (string, bool, error) {
	switch typ {
	case app.DestWallet:
		w, err := t.q.OwnedWallet(ctx, splittingdb.OwnedWalletParams{ID: id, UserID: userID})
		return w.Name, w.Active, notFound(err)
	case app.DestBeneficiary:
		b, err := t.q.OwnedBeneficiary(ctx, splittingdb.OwnedBeneficiaryParams{ID: id, UserID: userID})
		return b.Label, b.Active, notFound(err)
	}
	return "", false, app.ErrNotFound
}

func (t *tx) InsertRule(ctx context.Context, userID uuid.UUID, r app.NewRule) (uuid.UUID, error) {
	p := splittingdb.InsertRuleParams{UserID: userID, AmountKind: string(r.Kind), Priority: int32(r.Priority), Name: r.Name}
	if r.DestinationType == app.DestWallet {
		p.WalletID = &r.DestinationID
	} else {
		p.BeneficiaryID = &r.DestinationID
	}
	p.AmountKobo, p.PercentBps = amounts(r)
	id, err := t.q.InsertRule(ctx, p)
	if uniqueViolation(err, "split_rules_wallet_key", "split_rules_beneficiary_key") {
		return uuid.Nil, app.ErrRuleExists
	}
	return id, err
}

func amounts(r app.NewRule) (kobo, bps *int64) {
	if r.Kind == domain.Fixed {
		return &r.AmountKobo, nil
	}
	return nil, &r.PercentBps
}

func (t *tx) LockRule(ctx context.Context, userID, id uuid.UUID) error {
	_, err := t.q.LockRule(ctx, splittingdb.LockRuleParams{ID: id, UserID: userID})
	return notFound(err)
}

func (t *tx) UpdateRule(ctx context.Context, userID, id uuid.UUID, r app.NewRule) error {
	kobo, bps := amounts(r)
	return t.q.UpdateRuleAmount(ctx, splittingdb.UpdateRuleAmountParams{ID: id, UserID: userID,
		AmountKind: string(r.Kind), AmountKobo: kobo, PercentBps: bps, Priority: int32(r.Priority), Name: r.Name})
}

func (t *tx) SetRuleStatus(ctx context.Context, userID, id uuid.UUID, status string) error {
	return t.q.SetRuleStatus(ctx, splittingdb.SetRuleStatusParams{ID: id, UserID: userID, Status: status})
}

func (t *tx) DeleteRule(ctx context.Context, userID, id uuid.UUID) error {
	n, err := t.q.DeleteRule(ctx, splittingdb.DeleteRuleParams{ID: id, UserID: userID})
	if err == nil && n == 0 {
		return app.ErrNotFound
	}
	return err
}

// LockSalary takes the customer's salary account row lock (creating the
// account if this is their first money movement) and reads the balance.
func (t *tx) LockSalary(ctx context.Context, userID uuid.UUID) (int64, error) {
	acct, err := ledgerpg.LockOwnedAccount(ctx, t.db, ledger.KindSalary, userID)
	if err != nil {
		return 0, err
	}
	return ledgerpg.Balance(ctx, t.db, acct)
}

func (t *tx) UserClosed(ctx context.Context, userID uuid.UUID) (bool, error) {
	return t.q.UserClosed(ctx, userID)
}

func (t *tx) NotVerified(ctx context.Context, userID uuid.UUID) (bool, error) {
	return t.q.NotVerified(ctx, userID)
}

func (t *tx) Audit(ctx context.Context, userID uuid.UUID, action string, ruleID uuid.UUID, metadata map[string]any) error {
	return audit.Customer(ctx, t.db, userID, action, "split_rule", ruleID, metadata)
}

func (t *tx) InsertExecution(ctx context.Context, e app.Execution) (uuid.UUID, time.Time, error) {
	row, err := t.q.InsertExecution(ctx, splittingdb.InsertExecutionParams{UserID: e.UserID, Trigger: e.Trigger,
		SalaryPaymentID: e.SalaryPaymentID, BaseKobo: e.BaseKobo, AvailableKobo: e.AvailableKobo, AllocatedKobo: e.Allocated,
		RequestID: e.RequestID})
	if errors.Is(err, pgx.ErrNoRows) { // ON CONFLICT DO NOTHING: already split
		return uuid.Nil, time.Time{}, app.ErrAlreadySplit
	}
	return row.ID, row.CreatedAt, err
}

func (t *tx) move(ctx context.Context, userID uuid.UUID, to uuid.UUID, amount int64, ref, kind, memo string) (uuid.UUID, error) {
	salary, err := ledgerpg.FindAccount(ctx, t.db, ledger.KindSalary, userID)
	if err != nil {
		return uuid.Nil, err
	}
	return ledgerpg.Post(ctx, t.db, ledger.Entry{Reference: ref, Kind: kind, Memo: memo,
		Postings: []ledger.Posting{{AccountID: salary, Amount: -amount}, {AccountID: to, Amount: amount}}})
}

func (t *tx) FundWallet(ctx context.Context, userID, walletID uuid.UUID, amount int64, ref string) (uuid.UUID, error) {
	wallet, err := ledgerpg.EnsureAccount(ctx, t.db, ledger.KindWallet, &walletID)
	if err != nil {
		return uuid.Nil, err
	}
	return t.move(ctx, userID, wallet, amount, ref, "split_wallet", "Split to wallet")
}

func (t *tx) HoldForTransfer(ctx context.Context, userID, transferID uuid.UUID, amount int64) (uuid.UUID, error) {
	inFlight, err := ledgerpg.SystemAccount(ctx, t.db, ledger.KindTransfersInFlight)
	if err != nil {
		return uuid.Nil, err
	}
	return t.move(ctx, userID, inFlight, amount, "transfer-out:"+transferID.String(), "transfer_out", "Transfer to beneficiary")
}

func (t *tx) InsertLine(ctx context.Context, execID uuid.UUID, l app.LineRecord) (uuid.UUID, error) {
	priority := int32(l.Priority)
	return t.q.InsertLine(ctx, splittingdb.InsertLineParams{ExecutionID: execID, Position: int32(l.Position), RuleID: l.RuleID,
		DestinationKind: l.DestinationType, DestinationLabel: l.Label, RequestedKobo: l.Requested,
		AllocatedKobo: l.Allocated, Outcome: string(l.Outcome), EntryID: l.EntryID, Priority: &priority})
}

func (t *tx) InsertTransfer(ctx context.Context, tr app.Transfer) error {
	return t.q.InsertTransfer(ctx, splittingdb.InsertTransferParams{ID: tr.ID, UserID: tr.UserID, SplitLineID: &tr.LineID,
		Reference: tr.Reference, AmountKobo: tr.AmountKobo, BankCode: tr.Bank.Code, BankName: tr.Bank.Name,
		AccountNumber: tr.Bank.Number, AccountName: tr.Bank.AccountName, Narration: tr.Bank.Narration})
}

func (t *tx) Contact(ctx context.Context, userID uuid.UUID) (string, string, error) {
	c, err := t.q.Contact(ctx, userID)
	return c.FirstName, c.Email, err
}

func (t *tx) Enqueue(ctx context.Context, kind string, payload any) error {
	return jobs.Enqueue(ctx, t.db, kind, payload)
}

func (t *tx) RuleRuns(ctx context.Context, userID, ruleID uuid.UUID) ([]app.RuleRunRecord, error) {
	rows, err := t.q.RuleRuns(ctx, splittingdb.RuleRunsParams{RuleID: ruleID, UserID: userID})
	out := make([]app.RuleRunRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.RuleRunRecord{ExecutionID: r.ExecutionID, CreatedAt: r.CreatedAt, Trigger: r.Trigger,
			Requested: r.RequestedKobo, Allocated: r.AllocatedKobo, AvailableBefore: r.AvailableBefore,
			Outcome: domain.Outcome(r.Outcome), EntryID: r.EntryID, TransferStatus: r.TransferStatus})
	}
	return out, err
}
