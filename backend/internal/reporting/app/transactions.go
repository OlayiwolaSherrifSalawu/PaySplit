package app

import (
	"context"
	"encoding/base64"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

const (
	defaultLimit = 25
	maxLimit     = 100
	salaryLabel  = "Salary account"
	// FailedNextStep tells the customer what happens after a failed transfer.
	FailedNextStep = "The money is back in your salary account. It will be included in your next split, or you can run a split now."
)

// TxFilter narrows the transaction list (FR-22). Zero values mean "any".
type TxFilter struct {
	Type, Status  string
	WalletsOnly   bool // anything in or out of any of the customer's wallets
	WalletID      *uuid.UUID
	BeneficiaryID *uuid.UUID
	From, To      *time.Time // [From, To) instants, already in Lagos time
	Query         string     // matches reference or description, any case
	Cursor        string     // opaque; "" = newest first
	Limit         int        // 1..100, default 25
}

type TxView struct {
	ID          uuid.UUID `json:"id"` // journal entry id
	Reference   string    `json:"reference"`
	Type        string    `json:"type"`
	Description string    `json:"description"`
	Source      string    `json:"source"`
	Destination string    `json:"destination"`
	Direction   string    `json:"direction"` // "in" | "out" | "internal"
	AmountKobo  int64     `json:"amountKobo"`
	Amount      string    `json:"amount"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	// Attempts is how many times a transfer has been sent. A pending
	// transfer sent more than once is retrying (FR-22).
	Attempts int  `json:"attempts"`
	Retrying bool `json:"retrying"`
}

type TxPage struct {
	Items      []TxView `json:"items"`
	NextCursor string   `json:"nextCursor"`
}

type TxDetail struct {
	TxView
	ProviderReference string     `json:"providerReference"`
	FailureReason     string     `json:"failureReason"`
	NextStep          string     `json:"nextStep"`
	FeeKobo           int64      `json:"feeKobo"` // always 0: the provider fee is not charged to the customer
	Fee               string     `json:"fee"`
	ExecutionID       *uuid.UUID `json:"executionId"`
	RuleID            *uuid.UUID `json:"ruleId"`
	Trigger           string     `json:"trigger"` // "auto" | "manual" | ""
	ReceiptAvailable  bool       `json:"receiptAvailable"`
	LastAttemptAt     *time.Time `json:"lastAttemptAt"`
}

// Transactions is one page of the customer's history, newest first.
func (s *Service) Transactions(ctx context.Context, userID uuid.UUID, f TxFilter) (TxPage, error) {
	if f.Type != "" && entryKinds[f.Type] == "" {
		return TxPage{}, invalid("type", "Choose a transaction type from the list")
	}
	if f.Status != "" && !statuses[f.Status] {
		return TxPage{}, invalid("status", "Choose a status from the list")
	}
	if f.Limit == 0 {
		f.Limit = defaultLimit
	}
	if f.Limit < 1 || f.Limit > maxLimit {
		return TxPage{}, invalid("limit", "Ask for 1 to 100 transactions at a time")
	}
	if f.From != nil && f.To != nil && !f.From.Before(*f.To) {
		return TxPage{}, invalid("to", "The end date must be after the start date")
	}
	var after *Cursor
	if f.Cursor != "" {
		c, ok := decodeCursor(f.Cursor)
		if !ok {
			return TxPage{}, invalid("cursor", "This page link has expired. Start from the first page.")
		}
		after = &c
	}
	f.Query = strings.TrimSpace(f.Query)
	// One extra row says whether there is a next page.
	recs, err := s.Store.Transactions(ctx, userID, f, after, f.Limit+1)
	if err != nil {
		return TxPage{}, err
	}
	page := TxPage{Items: make([]TxView, 0, min(len(recs), f.Limit))}
	for i, r := range recs {
		if i == f.Limit {
			last := recs[i-1]
			page.NextCursor = encodeCursor(Cursor{CreatedAt: last.CreatedAt, ID: last.EntryID})
			break
		}
		page.Items = append(page.Items, view(r))
	}
	return page, nil
}

// Transaction is one entry with everything the detail page shows. Another
// customer's entry is ErrNotFound, never a 403: its existence isn't theirs
// to know.
func (s *Service) Transaction(ctx context.Context, userID, id uuid.UUID) (TxDetail, error) {
	r, err := s.Store.Transaction(ctx, userID, id)
	if err != nil {
		return TxDetail{}, err
	}
	d := TxDetail{TxView: view(r), FailureReason: r.FailureReason, Fee: money.FormatNaira(0),
		ExecutionID: r.ExecutionID, RuleID: r.RuleID, Trigger: r.Trigger, LastAttemptAt: r.LastAttemptAt}
	d.ProviderReference = r.TransferProvider
	if r.Kind == entryKinds[TypeSalary] {
		d.ProviderReference = r.SalaryProvider
	}
	if d.Status == StatusFailed {
		d.NextStep = FailedNextStep
	}
	d.ReceiptAvailable = d.Status == StatusSuccessful
	return d, nil
}

// view puts one record into the customer's words.
func view(r TxRecord) TxView {
	v := TxView{ID: r.EntryID, Reference: r.EntryReference, Description: r.Description, AmountKobo: r.AmountKobo,
		Amount: money.FormatNaira(r.AmountKobo), Status: r.Status, CreatedAt: r.CreatedAt}
	if r.Kind == entryKinds[TypeTransfer] {
		v.Attempts = r.Attempts
		v.Retrying = r.Status == StatusPending && r.Attempts > 1
	}
	switch r.Kind {
	case "salary_in":
		v.Type, v.Source, v.Destination, v.Direction = TypeSalary, "Employer payment", salaryLabel, "in"
	case "split_wallet":
		v.Type, v.Source, v.Destination, v.Direction = TypeWalletAllocation, salaryLabel, "Wallet: "+r.LineLabel, "internal"
	case "transfer_out":
		v.Type, v.Source, v.Destination, v.Direction = TypeTransfer, salaryLabel, payee(r), "out"
		v.Reference = r.TransferRef // the reference the bank and the customer see
	case "transfer_failed":
		v.Type, v.Source, v.Destination, v.Direction = TypeRefund, "Transfer to "+r.AccountName+" (failed)", salaryLabel, "in"
	case "transfer_reversed":
		v.Type, v.Source, v.Destination, v.Direction = TypeReversal, "Transfer to "+r.AccountName+" (returned by bank)", salaryLabel, "in"
	case "wallet_withdraw":
		v.Type, v.Source, v.Destination, v.Direction = TypeWithdrawal, "Wallet: "+r.WalletName, salaryLabel, "internal"
	}
	return v
}

// payee names a beneficiary with only the last four digits of the account.
func payee(r TxRecord) string {
	last4 := r.AccountNumber
	if len(last4) > 4 {
		last4 = last4[len(last4)-4:]
	}
	return r.AccountName + " · " + r.BankName + " · ****" + last4
}

// The cursor is opaque to the client: base64 of "created_at|id".
func encodeCursor(c Cursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func decodeCursor(s string) (Cursor, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, false
	}
	at, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return Cursor{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Cursor{}, false
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, false
	}
	return Cursor{CreatedAt: t, ID: u}, true
}
