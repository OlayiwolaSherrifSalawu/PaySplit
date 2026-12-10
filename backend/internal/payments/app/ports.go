package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
)

var (
	ErrNotFound = errors.New("payments: not found")
	// ErrDuplicateEntry: this event's ledger entry already exists.
	ErrDuplicateEntry = errors.New("payments: already recorded")
)

// Store persists payments data.
type Store interface {
	SalaryDay(ctx context.Context, userID uuid.UUID) (int, error) // ErrNotFound when unset
	SetSalaryDay(ctx context.Context, userID uuid.UUID, day int, now time.Time) error

	VirtualAccount(ctx context.Context, userID uuid.UUID) (VirtualAccount, error) // ErrNotFound
	// ProvisionFailed says whether creating the salary account has run out
	// of tries; RetryProvision queues it again (a no-op when it hasn't).
	ProvisionFailed(ctx context.Context, userID uuid.UUID) (bool, error)
	RetryProvision(ctx context.Context, userID uuid.UUID) error
	RecentSalaryPayments(ctx context.Context, userID uuid.UUID, limit int) ([]SalaryPayment, error)
	SalaryBalance(ctx context.Context, userID uuid.UUID) (int64, error) // 0 when no account yet
	Transfer(ctx context.Context, id uuid.UUID) (Transfer, error)       // ErrNotFound
	// RecordAttempt counts a send attempt; it commits on its own, before
	// the provider is called, so a crash mid-call still counts.
	RecordAttempt(ctx context.Context, id uuid.UUID, at time.Time) error
	// RecordAttemptError keeps a safe summary of why the last attempt failed.
	RecordAttemptError(ctx context.Context, id uuid.UUID, summary string) error
	// RecordPayIn keeps the admin's simulated pay-in and its outcome (FR-32).
	RecordPayIn(ctx context.Context, adminID, userID uuid.UUID, amountKobo int64, reference string, outcome Outcome) (uuid.UUID, error)

	// InTx runs fn in one database transaction: commit if it returns nil.
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx is what a money-in transaction can do. Everything in it commits or
// rolls back together: the payment row, the ledger entry and the email job.
type Tx interface {
	VirtualAccountByRef(ctx context.Context, ref string) (VirtualAccount, Customer, error) // ErrNotFound
	SaveVirtualAccount(ctx context.Context, userID uuid.UUID, va VirtualAccount, now time.Time) error
	SalaryAccountID(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) // created on first use
	// LockSalary takes the salary account's row lock until the transaction
	// ends (created on first use). Closing an account takes the same lock.
	LockSalary(ctx context.Context, userID uuid.UUID) (uuid.UUID, error)
	// UserClosed says whether the customer closed their account.
	UserClosed(ctx context.Context, userID uuid.UUID) (bool, error)
	ClearingAccountID(ctx context.Context) (uuid.UUID, error)
	Post(ctx context.Context, e ledger.Entry) (uuid.UUID, error) // ErrDuplicateEntry
	InsertSalaryPayment(ctx context.Context, p SalaryPayment) (uuid.UUID, error)
	SalaryBalance(ctx context.Context, userID uuid.UUID) (int64, error)
	Enqueue(ctx context.Context, kind string, payload any) error
	EnqueueAt(ctx context.Context, kind string, payload any, runAt time.Time) error

	// LockTransfer locks a transfer row by our reference (ErrNotFound).
	LockTransfer(ctx context.Context, reference string) (Transfer, error)
	SetTransferStatus(ctx context.Context, id uuid.UUID, status PayoutStatus, reason, providerRef string) error
	// LedgerAccountID is the customer's salary account or a system account.
	LedgerAccountID(ctx context.Context, kind string, userID uuid.UUID) (uuid.UUID, error)
}

// Customer is who a salary account belongs to (for the email).
type Customer struct {
	UserID    uuid.UUID
	FirstName string
	Email     string
}

type SalaryPayment struct {
	UserID     uuid.UUID
	Provider   string
	Reference  string
	AmountKobo int64
	PaidAt     time.Time
	EntryID    uuid.UUID
}

// ValidationError carries one message per invalid field.
type ValidationError struct{ Fields map[string]string }

func (e ValidationError) Error() string { return "payments: invalid input" }
