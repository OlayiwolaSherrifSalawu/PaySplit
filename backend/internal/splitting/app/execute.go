package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/domain"
)

const (
	TriggerAuto   = "auto"
	TriggerManual = "manual"
	historySize   = 20
)

// LineView is one rule's result, in a preview or in history.
type LineView struct {
	Priority         int        `json:"priority"`
	RuleID           uuid.UUID  `json:"ruleId"` // the rule this line came from
	DestinationType  string     `json:"destinationType"`
	DestinationLabel string     `json:"destinationLabel"`
	RequestedKobo    int64      `json:"requestedKobo"`
	Requested        string     `json:"requested"`
	AllocatedKobo    int64      `json:"allocatedKobo"`
	Allocated        string     `json:"allocated"`
	Outcome          string     `json:"outcome"`
	Reason           string     `json:"reason"` // why it was skipped; "" when allocated
	TransferStatus   string     `json:"transferStatus,omitempty"`
	EntryID          *uuid.UUID `json:"entryId"` // the ledger entry (the transaction) for an allocated line
}

// PreviewView is what Run Now would do right now.
type PreviewView struct {
	AvailableKobo int64      `json:"availableKobo"`
	Available     string     `json:"available"`
	AllocatedKobo int64      `json:"allocatedKobo"`
	Allocated     string     `json:"allocated"`
	Lines         []LineView `json:"lines"`
}

// ExecutionView is one run, as split history shows it.
// Remaining is what stayed in the salary account: available − allocated.
type ExecutionView struct {
	ID                uuid.UUID  `json:"id"`
	Trigger           string     `json:"trigger"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"createdAt"`
	BaseKobo          int64      `json:"baseKobo"`
	Base              string     `json:"base"`
	AvailableKobo     int64      `json:"availableKobo"`
	Available         string     `json:"available"`
	AllocatedKobo     int64      `json:"allocatedKobo"`
	Allocated         string     `json:"allocated"`
	WalletsKobo       int64      `json:"walletsKobo"`
	Wallets           string     `json:"wallets"`
	BeneficiariesKobo int64      `json:"beneficiariesKobo"`
	Beneficiaries     string     `json:"beneficiaries"`
	RemainingKobo     int64      `json:"remainingKobo"`
	Remaining         string     `json:"remaining"`
	Lines             []LineView `json:"lines"`
}

// planned is a plan line with the rule it came from.
type planned struct {
	rule Rule
	line domain.Line
}

// plan runs the pure split function over the rules whose destination still
// exists; the others are skipped without touching the money available.
func plan(base, available int64, rules []Rule) ([]planned, int64) {
	byID := make(map[uuid.UUID]Rule, len(rules))
	all := make([]domain.Rule, 0, len(rules))
	usable := make([]domain.Rule, 0, len(rules))
	for _, r := range rules {
		byID[r.ID] = r
		all = append(all, r.plan())
		if r.DestinationActive {
			usable = append(usable, r.plan())
		}
	}
	lines := make(map[uuid.UUID]domain.Line, len(usable))
	for _, l := range domain.Plan(base, available, usable) {
		lines[l.RuleID] = l
	}
	out := make([]planned, 0, len(rules))
	var total int64
	for _, dr := range domain.Ordered(all) {
		l, ok := lines[dr.ID]
		if !ok {
			l = domain.Line{RuleID: dr.ID, Requested: dr.Requested(base), Outcome: domain.SkippedDestinationUnavailable}
		}
		total += l.Allocated
		out = append(out, planned{rule: byID[dr.ID], line: l})
	}
	return out, total
}

func lineView(l LineRecord) LineView {
	return LineView{Priority: l.Priority, RuleID: l.RuleID, DestinationType: l.DestinationType, DestinationLabel: l.Label,
		RequestedKobo: l.Requested, Requested: money.FormatNaira(l.Requested),
		AllocatedKobo: l.Allocated, Allocated: money.FormatNaira(l.Allocated),
		Outcome: string(l.Outcome), Reason: Reason(l.Outcome), TransferStatus: l.TransferStatus, EntryID: l.EntryID}
}

// Status is derived when read, so a transfer settling later changes it:
// pending while any transfer is in flight; failed when nothing ended up
// allocated; partial when something was skipped or a transfer failed;
// otherwise successful.
func Status(lines []LineRecord) string {
	var landed, missed bool
	for _, l := range lines {
		switch {
		case l.TransferStatus == "pending":
			return "pending"
		case l.Outcome != domain.Allocated, l.TransferStatus == "failed", l.TransferStatus == "reversed":
			missed = true
		default:
			landed = true
		}
	}
	switch {
	case !landed:
		return "failed"
	case missed:
		return "partial"
	}
	return "successful"
}

func executionView(e Execution) ExecutionView {
	v := ExecutionView{ID: e.ID, Trigger: e.Trigger, Status: Status(e.Lines), CreatedAt: e.CreatedAt,
		BaseKobo: e.BaseKobo, Base: money.FormatNaira(e.BaseKobo),
		AvailableKobo: e.AvailableKobo, Available: money.FormatNaira(e.AvailableKobo),
		AllocatedKobo: e.Allocated, Allocated: money.FormatNaira(e.Allocated),
		RemainingKobo: e.AvailableKobo - e.Allocated, Remaining: money.FormatNaira(e.AvailableKobo - e.Allocated),
		Lines: make([]LineView, 0, len(e.Lines))}
	for _, l := range e.Lines {
		v.Lines = append(v.Lines, lineView(l))
		if l.DestinationType == DestBeneficiary {
			v.BeneficiariesKobo += l.Allocated
		} else {
			v.WalletsKobo += l.Allocated
		}
	}
	v.Wallets, v.Beneficiaries = money.FormatNaira(v.WalletsKobo), money.FormatNaira(v.BeneficiariesKobo)
	return v
}

// unsplit is the salary Run Now may split: the payments no run has split
// yet (FR-18), never more than the balance. What an earlier split left
// over is not in it: that salary has had its run.
func unsplit(payments []SalaryPayment, balance int64) (ids []uuid.UUID, kobo int64) {
	for _, p := range payments {
		ids = append(ids, p.ID)
		kobo += p.AmountKobo
	}
	return ids, max(min(kobo, balance), 0)
}

// Preview shows what Run Now would do with the salary not split yet. It
// takes no lock: Run Now re-plans under the lock, so a preview can only be
// out of date, never cause a double allocation.
func (s *Service) Preview(ctx context.Context, userID uuid.UUID) (PreviewView, error) {
	balance, err := s.Store.SalaryBalance(ctx, userID)
	if err != nil {
		return PreviewView{}, err
	}
	rules, err := s.Store.Rules(ctx, userID, true)
	if err != nil {
		return PreviewView{}, err
	}
	payments, err := s.Store.UnsplitPayments(ctx, userID)
	if err != nil {
		return PreviewView{}, err
	}
	_, available := unsplit(payments, balance)
	lines, total := plan(available, available, rules)
	v := PreviewView{AvailableKobo: available, Available: money.FormatNaira(available), AllocatedKobo: total,
		Allocated: money.FormatNaira(total), Lines: make([]LineView, 0, len(lines))}
	for _, p := range lines {
		v.Lines = append(v.Lines, lineView(record(p, 0)))
	}
	return v, nil
}

// RunNow splits every salary payment no run has split yet (base =
// available = their total). Salary already split is never split again.
func (s *Service) RunNow(ctx context.Context, userID, requestID uuid.UUID) (ExecutionView, error) {
	e, err := s.execute(ctx, userID, TriggerManual, nil, &requestID, 0)
	return executionView(e), err
}

// AutoSplitJob is the payload payments queues when salary arrives.
type AutoSplitJob struct {
	UserID          uuid.UUID `json:"userId"`
	SalaryPaymentID uuid.UUID `json:"salaryPaymentId"`
	AmountKobo      int64     `json:"amountKobo"`
}

// HandleAutoSplit splits one salary payment. The job may run more than
// once; the execution's unique salary payment makes every run after the
// first a no-op.
func (s *Service) HandleAutoSplit(ctx context.Context, payload json.RawMessage) error {
	var job AutoSplitJob
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("splitting: decode auto split job: %w", err)
	}
	_, err := s.execute(ctx, job.UserID, TriggerAuto, &job.SalaryPaymentID, nil, job.AmountKobo)
	if errors.Is(err, ErrAlreadySplit) || errors.Is(err, ErrNoActiveRules) || errors.Is(err, ErrAccountClosed) || errors.Is(err, ErrNotVerified) {
		return nil
	}
	return err
}

func record(p planned, pos int) LineRecord {
	l := LineRecord{Position: pos, Priority: p.rule.Priority, RuleID: p.rule.ID, DestinationType: p.rule.DestinationType, Label: p.rule.Label,
		Requested: p.line.Requested, Allocated: p.line.Allocated, Outcome: p.line.Outcome}
	if p.rule.DestinationType == DestBeneficiary && p.line.Outcome == domain.Allocated {
		l.TransferStatus = "pending"
	}
	return l
}

// execute runs the active rules in one transaction, under the salary
// account lock, so two runs for the same customer (auto and Run Now, or
// two Run Now clicks) go one after the other. Each salary payment is split
// by one run only, whichever comes first (FR-18). base is ignored for Run Now.
//
// A Run Now request ID that already made a run returns that run. The check
// is under the lock and before the balance check, so a retry after a
// successful run gets the run back, not "nothing to split". The unique
// (user_id, request_id) index is the backstop.
func (s *Service) execute(ctx context.Context, userID uuid.UUID, trigger string, payment, request *uuid.UUID, base int64) (Execution, error) {
	var e Execution
	err := s.Store.InTx(ctx, func(tx Tx) error {
		available, err := tx.LockSalary(ctx, userID)
		if err != nil {
			return err
		}
		// Closing takes the same lock, so a close that committed first is
		// seen here: a closed account's rules never move money (FR-25).
		closed, err := tx.UserClosed(ctx, userID)
		if err != nil {
			return err
		}
		if closed {
			return ErrAccountClosed
		}
		// Rules saved while verified don't run while the customer must
		// verify again (FR-06). The salary waits; Run Now can split it later.
		held, err := tx.NotVerified(ctx, userID)
		if err != nil {
			return err
		}
		if held {
			return ErrNotVerified
		}
		if request != nil {
			prev, err := tx.ExecutionByRequest(ctx, userID, *request)
			if err == nil {
				e = prev
				return nil
			}
			if !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		payments, err := tx.UnsplitPayments(ctx, userID)
		if err != nil {
			return err
		}
		var splitting []uuid.UUID
		if trigger == TriggerManual {
			if splitting, available = unsplit(payments, available); available == 0 {
				return ErrNothingToSplit
			}
			base = available
		} else {
			if !slices.ContainsFunc(payments, func(p SalaryPayment) bool { return p.ID == *payment }) {
				return ErrAlreadySplit
			}
			splitting = []uuid.UUID{*payment}
		}
		rules, err := tx.Rules(ctx, userID, true)
		if err != nil {
			return err
		}
		if len(rules) == 0 {
			return ErrNoActiveRules
		}
		lines, total := plan(base, max(available, 0), rules)
		e = Execution{UserID: userID, Trigger: trigger, SalaryPaymentID: payment, RequestID: request, BaseKobo: base,
			AvailableKobo: max(available, 0), Allocated: total}
		// The execution goes in first: for an automatic run its unique
		// salary payment stops a repeat before any money moves.
		if e.ID, e.CreatedAt, err = tx.InsertExecution(ctx, e); err != nil {
			return err
		}
		// A run that moved nothing leaves the salary unsplit, so Run Now can
		// still split it once the rules are fixed.
		if total > 0 {
			if err := tx.MarkSplit(ctx, e.ID, splitting); err != nil {
				return err
			}
		}
		for i, p := range lines {
			l := record(p, i+1)
			if err := s.allocate(ctx, tx, userID, e.ID, p.rule, &l); err != nil {
				return err
			}
			e.Lines = append(e.Lines, l)
		}
		return s.summary(ctx, tx, userID, e)
	})
	return e, err
}

// allocate moves one line's money and records the line.
func (s *Service) allocate(ctx context.Context, tx Tx, userID, execID uuid.UUID, r Rule, l *LineRecord) error {
	if l.Outcome != domain.Allocated {
		_, err := tx.InsertLine(ctx, execID, *l)
		return err
	}
	if r.DestinationType == DestWallet {
		entry, err := tx.FundWallet(ctx, userID, r.DestinationID, l.Allocated, fmt.Sprintf("split:%s:%s", execID, r.ID))
		if err != nil {
			return err
		}
		l.EntryID = &entry
		_, err = tx.InsertLine(ctx, execID, *l)
		return err
	}
	transferID := uuid.New()
	entry, err := tx.HoldForTransfer(ctx, userID, transferID, l.Allocated)
	if err != nil {
		return err
	}
	l.EntryID = &entry
	lineID, err := tx.InsertLine(ctx, execID, *l)
	if err != nil {
		return err
	}
	// Our reference goes to the provider; it refuses a repeat, so a retried
	// send can never pay twice.
	ref := "PS-" + strings.ReplaceAll(transferID.String(), "-", "")
	if err := tx.InsertTransfer(ctx, Transfer{ID: transferID, UserID: userID, LineID: lineID, Reference: ref,
		AmountKobo: l.Allocated, Bank: r.Bank}); err != nil {
		return err
	}
	return tx.Enqueue(ctx, KindSendTransfer, map[string]string{"transferId": transferID.String()})
}

// summary queues the split summary notice (FR-24) in the same transaction.
func (s *Service) summary(ctx context.Context, tx Tx, userID uuid.UUID, e Execution) error {
	first, email, err := tx.Contact(ctx, userID)
	if err != nil {
		return err
	}
	var skipped int
	for _, l := range e.Lines {
		if l.Outcome != domain.Allocated {
			skipped++
		}
	}
	how := "automatically when your salary arrived"
	if e.Trigger == TriggerManual {
		how = "when you pressed Run Now"
	}
	allocated := money.FormatNaira(e.Allocated)
	return tx.Enqueue(ctx, KindNotify, map[string]any{
		"userId": userID, "event": "split_summary", "key": "split_summary:" + e.ID.String(),
		"title": "Salary split", "body": "₦" + allocated + " was split across your rules.",
		"email": map[string]any{"to": email, "toName": first, "template": "split_summary",
			"data": map[string]string{"firstName": first, "how": how, "allocated": allocated,
				"left": money.FormatNaira(e.AvailableKobo - e.Allocated), "rules": fmt.Sprint(len(e.Lines)), "skipped": fmt.Sprint(skipped)}},
	})
}

// History is the customer's last 20 runs, newest first.
func (s *Service) History(ctx context.Context, userID uuid.UUID) ([]ExecutionView, error) {
	execs, err := s.Store.RecentExecutions(ctx, userID, historySize)
	if err != nil {
		return nil, err
	}
	out := make([]ExecutionView, 0, len(execs))
	for _, e := range execs {
		out = append(out, executionView(e))
	}
	return out, nil
}
