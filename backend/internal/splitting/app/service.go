// Package app holds the split use cases: managing split rules (FR-14 to
// FR-17) and running them, automatically when salary arrives or when the
// customer presses Run Now (FR-18 to FR-20).
package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/domain"
)

// Job kinds. KindAutoSplit is queued by payments when salary arrives;
// KindSendTransfer is handled by payments. Both strings are a contract,
// repeated on each side and checked equal by a test.
const (
	KindAutoSplit    = "splitting.auto_split"
	KindSendTransfer = "payments.send_transfer"
	// KindNotify is the notifications context's job (FR-24): one per
	// event, with the email inside. A test checks the kinds match.
	KindNotify = "notifications.notify"
)

var (
	ErrNotFound               = errors.New("splitting: rule not found")
	ErrRuleExists             = errors.New("splitting: that destination already has a rule")
	ErrDestinationUnavailable = errors.New("splitting: the destination was archived or removed")
	ErrNothingToSplit         = errors.New("splitting: no salary left to split")
	ErrNoActiveRules          = errors.New("splitting: no active rules")
	ErrAccountClosed          = errors.New("splitting: account closed")
	ErrNotVerified            = errors.New("splitting: identity not verified")
	ErrAlreadySplit           = errors.New("splitting: this salary payment was already split")
)

// ValidationError carries one message per invalid field.
type ValidationError struct{ Fields map[string]string }

func (e ValidationError) Error() string { return "splitting: invalid input" }

const (
	DestWallet      = "wallet"
	DestBeneficiary = "beneficiary"

	StatusDraft  = "draft"
	StatusActive = "active"
	StatusPaused = "paused"
)

// Rule is a stored rule together with its destination's current state.
type Rule struct {
	ID                  uuid.UUID
	Name                string
	DestinationType     string
	DestinationID       uuid.UUID
	Label               string
	DestinationActive   bool
	DestinationCategory string
	Kind                domain.AmountKind
	AmountKobo          int64
	PercentBps          int64
	Priority            int
	Status              string
	CreatedAt           time.Time
	Bank                BankAccount // beneficiaries only
}

type BankAccount struct{ Code, Name, Number, AccountName, Narration string }

func (r Rule) plan() domain.Rule {
	return domain.Rule{ID: r.ID, Priority: r.Priority, CreatedAt: r.CreatedAt, Kind: r.Kind, AmountKobo: r.AmountKobo, PercentBps: r.PercentBps}
}

// NewRule is a validated rule to insert.
type NewRule struct {
	Name                   string
	DestinationType        string
	DestinationID          uuid.UUID
	Kind                   domain.AmountKind
	AmountKobo, PercentBps int64
	Priority               int
}

// Execution is one recorded run of the rules.
type Execution struct {
	ID                                 uuid.UUID
	UserID                             uuid.UUID
	Trigger                            string
	SalaryPaymentID                    *uuid.UUID
	RequestID                          *uuid.UUID // Run Now only (FR-18)
	BaseKobo, AvailableKobo, Allocated int64
	CreatedAt                          time.Time
	Lines                              []LineRecord
}

// LineRecord is one rule's result inside an execution.
type LineRecord struct {
	Position        int
	Priority        int // the rule's priority when the split ran
	RuleID          uuid.UUID
	DestinationType string
	Label           string
	Requested       int64
	Allocated       int64
	Outcome         domain.Outcome
	EntryID         *uuid.UUID
	TransferStatus  string // beneficiaries: pending, success, failed, reversed
}

// SalaryPayment is a salary that arrived and hasn't been split.
type SalaryPayment struct {
	ID         uuid.UUID
	AmountKobo int64
}

// Transfer is money leaving for a beneficiary (a payments-owned row).
type Transfer struct {
	ID, UserID, LineID uuid.UUID
	Reference          string
	AmountKobo         int64
	Bank               BankAccount
}

// Reader is what both a plain read and a transaction can do.
type Reader interface {
	Rules(ctx context.Context, userID uuid.UUID, activeOnly bool) ([]Rule, error)
	Rule(ctx context.Context, userID, id uuid.UUID) (Rule, error) // ErrNotFound
	SalaryBalance(ctx context.Context, userID uuid.UUID) (int64, error)
	// UnsplitPayments is the salary payments no run has split yet (FR-18).
	UnsplitPayments(ctx context.Context, userID uuid.UUID) ([]SalaryPayment, error)
	RecentExecutions(ctx context.Context, userID uuid.UUID, limit int) ([]Execution, error)
	// RuleRuns is the rule's lines across executions, newest first (max 20).
	RuleRuns(ctx context.Context, userID, ruleID uuid.UUID) ([]RuleRunRecord, error)
}

// RuleRunRecord is one execution of one rule, with what was left in salary
// when the rule's turn came.
type RuleRunRecord struct {
	ExecutionID     uuid.UUID
	CreatedAt       time.Time
	Trigger         string
	Requested       int64
	Allocated       int64
	AvailableBefore int64
	Outcome         domain.Outcome
	EntryID         *uuid.UUID
	TransferStatus  string
}

type Store interface {
	Reader
	InTx(ctx context.Context, fn func(Tx) error) error
}

type Tx interface {
	Reader
	// Destination reports a wallet or beneficiary the customer owns.
	Destination(ctx context.Context, userID uuid.UUID, typ string, id uuid.UUID) (label string, active bool, err error) // ErrNotFound
	InsertRule(ctx context.Context, userID uuid.UUID, r NewRule) (uuid.UUID, error)                                     // ErrRuleExists
	LockRule(ctx context.Context, userID, id uuid.UUID) error                                                           // ErrNotFound
	UpdateRule(ctx context.Context, userID, id uuid.UUID, r NewRule) error
	SetRuleStatus(ctx context.Context, userID, id uuid.UUID, status string) error
	DeleteRule(ctx context.Context, userID, id uuid.UUID) error // ErrNotFound

	// LockSalary locks the customer's salary ledger account row and returns
	// its balance. Every movement out of salary takes this lock first.
	LockSalary(ctx context.Context, userID uuid.UUID) (int64, error)
	// UserClosed says whether the customer closed their account.
	UserClosed(ctx context.Context, userID uuid.UUID) (bool, error)
	// NotVerified says whether the customer has a verification that isn't
	// approved, e.g. one asked to verify again (FR-06).
	NotVerified(ctx context.Context, userID uuid.UUID) (bool, error)
	// Audit records the customer's change to a rule in the audit log (FR-26).
	Audit(ctx context.Context, userID uuid.UUID, action string, ruleID uuid.UUID, metadata map[string]any) error
	InsertExecution(ctx context.Context, e Execution) (uuid.UUID, time.Time, error) // ErrAlreadySplit
	// MarkSplit records which salary payments a run split. A payment can be
	// marked once, ever: the database refuses a second run for it.
	MarkSplit(ctx context.Context, executionID uuid.UUID, payments []uuid.UUID) error
	// ExecutionByRequest is the run a Run Now request ID already made, with
	// its lines. ErrNotFound when the request is new.
	ExecutionByRequest(ctx context.Context, userID, requestID uuid.UUID) (Execution, error)
	// FundWallet posts salary −x, wallet +x.
	FundWallet(ctx context.Context, userID, walletID uuid.UUID, amount int64, reference string) (uuid.UUID, error)
	// HoldForTransfer posts salary −x, transfers_in_flight +x.
	HoldForTransfer(ctx context.Context, userID, transferID uuid.UUID, amount int64) (uuid.UUID, error)
	InsertLine(ctx context.Context, executionID uuid.UUID, l LineRecord) (uuid.UUID, error)
	InsertTransfer(ctx context.Context, t Transfer) error
	Contact(ctx context.Context, userID uuid.UUID) (firstName, email string, err error)
	Enqueue(ctx context.Context, kind string, payload any) error
}

type Service struct {
	Store Store
	Now   func() time.Time
}

func NewService(store Store, now func() time.Time) *Service {
	return &Service{Store: store, Now: now}
}
