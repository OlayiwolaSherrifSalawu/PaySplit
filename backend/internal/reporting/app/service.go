// Package app is the reporting context: read-only views over the money
// tables for the dashboard, transaction history, receipts, statements and
// the admin pages (FR-21 to FR-23, FR-30 to FR-32). It never writes: every
// number it shows comes from the ledger the other contexts post to.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("reporting: not found")

// ValidationError carries one message per invalid field.
type ValidationError struct{ Fields map[string]string }

func (e ValidationError) Error() string { return "reporting: invalid input" }

func invalid(field, msg string) error { return ValidationError{Fields: map[string]string{field: msg}} }

// Transaction types the API uses. Each is one ledger entry kind.
const (
	TypeSalary           = "salary"
	TypeWalletAllocation = "wallet_allocation"
	TypeTransfer         = "transfer"
	TypeRefund           = "refund"
	TypeReversal         = "reversal"
	TypeWithdrawal       = "withdrawal"
)

// Transaction statuses. Only a transfer can be anything but successful.
const (
	StatusSuccessful = "successful"
	StatusPending    = "pending"
	StatusFailed     = "failed"
	StatusReversed   = "reversed"
)

// entryKinds maps each type to the ledger entry kind it reads.
var entryKinds = map[string]string{
	TypeSalary:           "salary_in",
	TypeWalletAllocation: "split_wallet",
	TypeTransfer:         "transfer_out",
	TypeRefund:           "transfer_failed",
	TypeReversal:         "transfer_reversed",
	TypeWithdrawal:       "wallet_withdraw",
}

var statuses = map[string]bool{StatusSuccessful: true, StatusPending: true, StatusFailed: true, StatusReversed: true}

// EntryKind is the ledger entry kind for a transaction type ("" if unknown).
func EntryKind(typ string) string { return entryKinds[typ] }

// TxRecord is one ledger entry joined to what explains it: the split line,
// the transfer or the salary payment. The store fills it; the service turns
// it into words.
type TxRecord struct {
	EntryID          uuid.UUID
	EntryReference   string
	Kind             string
	CreatedAt        time.Time
	AmountKobo       int64
	Status           string
	Description      string
	WalletID         *uuid.UUID
	WalletName       string
	LineLabel        string // the split line's destination label at the time
	ExecutionID      *uuid.UUID
	RuleID           *uuid.UUID
	Trigger          string
	TransferID       *uuid.UUID
	TransferRef      string
	AccountName      string
	BankName         string
	AccountNumber    string
	FailureReason    string
	TransferProvider string // the provider's reference for a transfer
	SalaryProvider   string // the provider's reference for a salary payment
	Attempts         int    // send attempts, for a transfer
	LastAttemptAt    *time.Time
}

// Cursor is the last row of a page: the next page starts after it.
type Cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// Store reads the money tables. It never writes.
type Store interface {
	Transactions(ctx context.Context, userID uuid.UUID, f TxFilter, after *Cursor, limit int) ([]TxRecord, error)
	Transaction(ctx context.Context, userID, entryID uuid.UUID) (TxRecord, error) // ErrNotFound
	// StatementData is the balance before from, and every posting on the
	// customer's accounts in [from, to), oldest first.
	StatementData(ctx context.Context, userID uuid.UUID, from, to time.Time) (opening int64, lines []StatementLine, err error)
	CustomerName(ctx context.Context, userID uuid.UUID) (string, error) // ErrNotFound
	Dashboard(ctx context.Context, userID uuid.UUID, monthStart, monthEnd time.Time) (Figures, error)
	// Lifetime totals; ErrNotFound when the wallet or beneficiary isn't theirs.
	WalletActivity(ctx context.Context, userID, walletID uuid.UUID) (allocated, movedBack int64, err error)
	BeneficiaryActivity(ctx context.Context, userID, beneficiaryID uuid.UUID) (sent, pending int64, err error)

	// Admin reads (FR-29 to FR-31).
	AdminStats(ctx context.Context) (StatsRecord, error)
	AdminUsers(ctx context.Context, query string, verified *bool, offset int) ([]UserRecord, int, error)
	AdminUser(ctx context.Context, id uuid.UUID) (UserDetailRecord, error) // ErrNotFound unless a customer
	AdminSalaryPayments(ctx context.Context, q SalaryQuery) ([]SalaryRecord, int, error)
	AdminPayIns(ctx context.Context, limit int) ([]PayInRecord, error)
	AdminPayIn(ctx context.Context, id uuid.UUID) (PayInRecord, error) // ErrNotFound
	RunLines(ctx context.Context, executionID uuid.UUID) ([]RunLineRecord, error)

	// ClosureState is the money still held for a customer (salary plus
	// wallets) and how many of their transfers are in flight (FR-25).
	ClosureState(ctx context.Context, userID uuid.UUID) (balance int64, pendingTransfers int, err error)

	// The monthly summary (FR-24), for [from, to).
	MonthlyCustomers(ctx context.Context, from, to time.Time) ([]MonthRecipient, error)
	MonthlyFigures(ctx context.Context, userID uuid.UUID, from, to time.Time) (MonthFigures, error)
}

type Service struct {
	Store Store
	Now   func() time.Time
}

func NewService(store Store, now func() time.Time) *Service {
	return &Service{Store: store, Now: now}
}
