// Package domain holds the ledger's rules: what a valid journal entry is.
package domain

import (
	"errors"
	"math/big"

	"github.com/google/uuid"
)

// Account kinds. A salary account is owned by a user, a wallet account by a
// wallet; the others are single system accounts.
const (
	KindSalary            = "salary"
	KindWallet            = "wallet"
	KindProviderClearing  = "provider_clearing"
	KindTransfersInFlight = "transfers_in_flight" // sent, outcome unknown
	KindExternalPayouts   = "external_payouts"    // confirmed paid out
)

var (
	ErrNoReference    = errors.New("ledger: entry needs a reference")
	ErrNoKind         = errors.New("ledger: entry needs a kind")
	ErrTooFewPostings = errors.New("ledger: entry needs at least two postings")
	ErrZeroPosting    = errors.New("ledger: a posting can't be zero")
	ErrSameAccount    = errors.New("ledger: an account appears twice in one entry")
	ErrUnbalanced     = errors.New("ledger: postings don't sum to zero")
)

// Posting moves Amount kobo into (positive) or out of (negative) an account.
type Posting struct {
	AccountID uuid.UUID
	Amount    int64
}

// Entry is one money movement. Reference is a unique business key, so the
// same real-world event can never be posted twice.
type Entry struct {
	Reference string
	Kind      string
	Memo      string
	Postings  []Posting
}

// Validate applies the double-entry rule: at least two non-zero postings on
// different accounts that sum to exactly zero. The sum uses big.Int so that
// int64 overflow can't wrap an unbalanced entry round to zero.
func (e Entry) Validate() error {
	switch {
	case e.Reference == "":
		return ErrNoReference
	case e.Kind == "":
		return ErrNoKind
	case len(e.Postings) < 2:
		return ErrTooFewPostings
	}
	sum := new(big.Int)
	seen := make(map[uuid.UUID]bool, len(e.Postings))
	for _, p := range e.Postings {
		if p.Amount == 0 {
			return ErrZeroPosting
		}
		if seen[p.AccountID] {
			return ErrSameAccount
		}
		seen[p.AccountID] = true
		sum.Add(sum, big.NewInt(p.Amount))
	}
	if sum.Sign() != 0 {
		return ErrUnbalanced
	}
	return nil
}
