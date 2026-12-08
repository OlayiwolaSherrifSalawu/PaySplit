package app

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrProviderUnavailable: the provider failed or answered unexpectedly.
	// Our problem, not the customer's: retry later.
	ErrProviderUnavailable = errors.New("payments: provider unavailable")
	// ErrProviderTimeout: we stopped waiting for the provider. It may have
	// acted, so the outcome is checked before anything is retried. It is
	// also an ErrProviderUnavailable.
	ErrProviderTimeout = fmt.Errorf("%w: timed out", ErrProviderUnavailable)
	// ErrAccountNotFound: the bank says this account number doesn't exist.
	ErrAccountNotFound = errors.New("payments: bank account not found")

	ErrBadSignature = errors.New("payments: webhook signature invalid")
	ErrBadPayload   = errors.New("payments: webhook payload invalid")
	// ErrIgnoredEvent: a genuine event we don't act on (another event type,
	// another currency, not fully paid). Acknowledged, nothing recorded.
	ErrIgnoredEvent = errors.New("payments: event ignored")
)

// ReserveRequest asks the provider for a customer's own salary account.
// Reference is our user ID, so asking twice can't make two accounts.
type ReserveRequest struct {
	Reference, Name, Email string
	IDType, IDNumber       string // "bvn"/"nin" + number: the provider requires one
}

// VirtualAccount is the bank account a customer's employer pays salary into.
type VirtualAccount struct {
	Provider, Reference                            string
	BankName, BankCode, AccountNumber, AccountName string
}

type Bank struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// PaymentEvent is a confirmed incoming payment, already checked and parsed.
type PaymentEvent struct {
	Provider             string
	AccountReference     string // whose salary account (our user ID)
	TransactionReference string // provider's unique ID: the idempotency key
	AmountKobo           int64
	PaidAt               time.Time
}

// AccountProvider creates salary accounts.
type AccountProvider interface {
	ReserveAccount(ctx context.Context, r ReserveRequest) (VirtualAccount, error)
}

// WebhookCodec checks, reads and (for the simulated pay-in) writes the
// provider's webhook format.
type WebhookCodec interface {
	Verify(body []byte, signature string) bool
	Parse(body []byte) (PaymentEvent, error) // ErrIgnoredEvent / ErrBadPayload
	Build(ev PaymentEvent) (body []byte, signature string, err error)
	// ParseTransfer reads a disbursement outcome (ErrIgnoredEvent for
	// anything else); BuildTransfer writes one, for simulated payouts.
	ParseTransfer(body []byte) (TransferEvent, error)
	BuildTransfer(ev TransferEvent) (body []byte, signature string, err error)
}

// ProviderStatusError: the provider answered with an HTTP error status. It
// is an ErrProviderUnavailable.
type ProviderStatusError struct{ Code int }

func (e ProviderStatusError) Error() string {
	return fmt.Sprintf("payments: provider answered %d", e.Code)
}

func (e ProviderStatusError) Unwrap() error { return ErrProviderUnavailable }
