// Package app holds the wallet and beneficiary use cases. Creating them is
// configuration, so it is allowed before KYC approval; moving money into or
// out of them (M4) is not.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/domain"
)

const (
	MaxWallets       = domain.MaxWallets
	MaxBeneficiaries = domain.MaxBeneficiaries
)

var (
	ErrNotFound            = errors.New("destinations: not found")
	ErrWalletNotEmpty      = errors.New("destinations: wallet still holds money")
	ErrBeneficiaryExists   = errors.New("destinations: beneficiary already saved")
	ErrNameTaken           = errors.New("destinations: wallet name taken")
	ErrProviderUnavailable = errors.New("destinations: bank lookup unavailable")
	ErrAccountNotFound     = errors.New("destinations: bank account not found")
)

// ValidationError carries one message per invalid field.
type ValidationError struct{ Fields map[string]string }

func (e ValidationError) Error() string { return "destinations: invalid input" }

func invalid(field, msg string) error { return ValidationError{Fields: map[string]string{field: msg}} }

type Bank struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// BankDirectory is the provider's bank list and account-name lookup.
type BankDirectory interface {
	Banks(ctx context.Context) ([]Bank, error)                                       // ErrProviderUnavailable
	ResolveAccountName(ctx context.Context, bankCode, number string) (string, error) // ErrAccountNotFound / ErrProviderUnavailable
}

type Wallet struct {
	ID          uuid.UUID
	Name        string
	Category    string
	Description string
	TargetKobo  *int64
	BalanceKobo int64
	CreatedAt   time.Time
}

type Beneficiary struct {
	ID                                             uuid.UUID
	BankCode, BankName, AccountNumber, AccountName string
	Nickname, Category, Narration                  string
	CreatedAt                                      time.Time
}

type Store interface {
	ListWallets(ctx context.Context, userID uuid.UUID) ([]Wallet, error)
	ListBeneficiaries(ctx context.Context, userID uuid.UUID) ([]Beneficiary, error)
	InTx(ctx context.Context, fn func(Tx) error) error
}

type Tx interface {
	LockUser(ctx context.Context, userID uuid.UUID) error
	CountWallets(ctx context.Context, userID uuid.UUID) (int, error)
	InsertWallet(ctx context.Context, userID uuid.UUID, w Wallet) (Wallet, error) // ErrNameTaken
	WalletForUpdate(ctx context.Context, userID, id uuid.UUID) (Wallet, error)    // ErrNotFound; with balance
	UpdateWallet(ctx context.Context, userID, id uuid.UUID, w Wallet) (Wallet, error)
	ArchiveWallet(ctx context.Context, userID, id uuid.UUID, now time.Time) error
	CountBeneficiaries(ctx context.Context, userID uuid.UUID) (int, error)
	InsertBeneficiary(ctx context.Context, userID uuid.UUID, b Beneficiary) (Beneficiary, error)                            // ErrBeneficiaryExists
	ArchiveBeneficiary(ctx context.Context, userID, id uuid.UUID, now time.Time) error                                      // ErrNotFound
	UpdateBeneficiary(ctx context.Context, userID, id uuid.UUID, nickname, category, narration string) (Beneficiary, error) // ErrNotFound

	// Audit records the customer's change in the audit log (FR-26).
	Audit(ctx context.Context, userID uuid.UUID, action string, beneficiaryID uuid.UUID, metadata map[string]any) error

	// LockSalary locks the customer's salary ledger account row: always
	// before a wallet row, the same order a split uses.
	LockSalary(ctx context.Context, userID uuid.UUID) error
	// MoveToSalary posts wallet −x, salary +x under "withdraw:<requestID>".
	MoveToSalary(ctx context.Context, userID, walletID, requestID uuid.UUID, amount int64) error
	// WithdrawnFrom is the wallet a request ID already moved money out of;
	// found is false when the request is new.
	WithdrawnFrom(ctx context.Context, requestID uuid.UUID) (walletID uuid.UUID, found bool, err error)
}

type Service struct {
	Store Store
	Banks BankDirectory
	Now   func() time.Time
}

func NewService(store Store, banks BankDirectory, now func() time.Time) *Service {
	return &Service{Store: store, Banks: banks, Now: now}
}
