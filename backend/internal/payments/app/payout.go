package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// PayoutStatus is a transfer's state at the provider, in our words.
type PayoutStatus string

const (
	PayoutPending  PayoutStatus = "pending"
	PayoutSuccess  PayoutStatus = "success"
	PayoutFailed   PayoutStatus = "failed"
	PayoutReversed PayoutStatus = "reversed" // paid, then returned by the bank
)

func (s PayoutStatus) final() bool { return s != PayoutPending }

// Payout asks the provider to send money from our pooled balance.
// Reference is ours and unique: the provider refuses a repeat, which is
// what makes a retried send safe.
type Payout struct {
	Reference                                       string
	AmountKobo                                      int64
	BankCode, AccountNumber, AccountName, Narration string
}

type PayoutResult struct {
	Status            PayoutStatus
	ProviderReference string
	Reason            string
}

// ErrPayoutNotFound: the provider has no payout with this reference (the
// send never arrived).
var ErrPayoutNotFound = errors.New("payments: payout not found at provider")

// PayoutRejected: the provider refused the payout outright, so no money
// left. Unlike ErrProviderUnavailable this is final, not worth retrying.
type PayoutRejected struct{ Reason string }

func (e PayoutRejected) Error() string { return "payments: payout rejected: " + e.Reason }

// PayoutProvider sends money out and reports on it.
type PayoutProvider interface {
	// Disburse sends a payout. A reference the provider has already seen
	// returns that payout's current status, never a second payout.
	Disburse(ctx context.Context, p Payout) (PayoutResult, error)             // PayoutRejected / ErrProviderUnavailable
	PayoutStatus(ctx context.Context, reference string) (PayoutResult, error) // ErrPayoutNotFound / ErrProviderUnavailable
}

// TransferEvent is a checked disbursement webhook.
type TransferEvent struct {
	Reference         string // ours
	ProviderReference string
	AmountKobo        int64
	Status            PayoutStatus
	Reason            string
}

// Transfer is money going to a beneficiary.
type Transfer struct {
	ID, UserID                                     uuid.UUID
	Reference                                      string
	AmountKobo                                     int64
	BankCode, BankName, AccountNumber, AccountName string
	Status                                         PayoutStatus
	CreatedAt                                      time.Time
	Narration                                      string // the beneficiary's, copied when the split made it
	FirstName, Email                               string // the customer, for emails
}
