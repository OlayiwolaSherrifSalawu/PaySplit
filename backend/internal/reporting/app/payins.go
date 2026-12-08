package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
)

// PayInRunView follows one admin pay-in (FR-32): was the salary confirmed
// by the provider's webhook, and what did the automatic split do with it.
// Nothing is shown as done before it is.
type PayInRunView struct {
	ID              uuid.UUID `json:"id"`
	Admin           string    `json:"admin"` // the admin's email
	UserID          uuid.UUID `json:"userId"`
	Customer        string    `json:"customer"`
	AmountKobo      int64     `json:"amountKobo"`
	Amount          string    `json:"amount"`
	Reference       string    `json:"reference"`
	Outcome         string    `json:"outcome"` // what the webhook path answered: credited, duplicate, …
	CreatedAt       time.Time `json:"createdAt"`
	SalaryConfirmed bool      `json:"salaryConfirmed"` // a salary payment with this reference exists
	Split           *RunSplit `json:"split"`           // nil until the automatic split has run
}

// RunSplit is the automatic split a pay-in triggered.
type RunSplit struct {
	Status        string    `json:"status"` // successful, partial, pending or failed
	BaseKobo      int64     `json:"baseKobo"`
	Base          string    `json:"base"`
	AllocatedKobo int64     `json:"allocatedKobo"`
	Allocated     string    `json:"allocated"`
	RemainingKobo int64     `json:"remainingKobo"` // left in salary
	Remaining     string    `json:"remaining"`
	Lines         []RunLine `json:"lines"`
}

type RunLine struct {
	Priority       int    `json:"priority"`
	Destination    string `json:"destination"`
	RequestedKobo  int64  `json:"requestedKobo"`
	Requested      string `json:"requested"`
	AllocatedKobo  int64  `json:"allocatedKobo"`
	Allocated      string `json:"allocated"`
	Outcome        string `json:"outcome"`
	Reason         string `json:"reason"` // why it was skipped; "" when allocated
	TransferStatus string `json:"transferStatus"`
}

// Records the store returns.
type (
	PayInRecord struct {
		ID, UserID                          uuid.UUID
		Admin, Customer, Reference, Outcome string
		AmountKobo                          int64
		CreatedAt                           time.Time
		SalaryPaymentID                     *uuid.UUID
		ExecutionID                         *uuid.UUID
		BaseKobo, AvailableKobo, Allocated  int64
	}
	RunLineRecord struct {
		Priority             int
		Destination, Outcome string
		Requested, Allocated int64
		TransferStatus       string
	}
)

func (s *Service) AdminPayIns(ctx context.Context, limit int) ([]PayInRunView, error) {
	rs, err := s.Store.AdminPayIns(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]PayInRunView, 0, len(rs))
	for _, r := range rs {
		out = append(out, payInView(r))
	}
	return out, nil
}

// AdminPayIn is one run with its split, once the split exists.
func (s *Service) AdminPayIn(ctx context.Context, id uuid.UUID) (PayInRunView, error) {
	r, err := s.Store.AdminPayIn(ctx, id)
	if err != nil {
		return PayInRunView{}, err
	}
	v := payInView(r)
	if r.ExecutionID == nil {
		return v, nil
	}
	lines, err := s.Store.RunLines(ctx, *r.ExecutionID)
	if err != nil {
		return PayInRunView{}, err
	}
	sp := &RunSplit{Status: runStatus(lines), BaseKobo: r.BaseKobo, Base: money.FormatNaira(r.BaseKobo),
		AllocatedKobo: r.Allocated, Allocated: money.FormatNaira(r.Allocated),
		RemainingKobo: r.AvailableKobo - r.Allocated, Remaining: money.FormatNaira(r.AvailableKobo - r.Allocated),
		Lines: make([]RunLine, 0, len(lines))}
	for _, l := range lines {
		sp.Lines = append(sp.Lines, RunLine{Priority: l.Priority, Destination: l.Destination,
			RequestedKobo: l.Requested, Requested: money.FormatNaira(l.Requested),
			AllocatedKobo: l.Allocated, Allocated: money.FormatNaira(l.Allocated),
			Outcome: l.Outcome, Reason: skipReasons[l.Outcome], TransferStatus: l.TransferStatus})
	}
	v.Split = sp
	return v, nil
}

func payInView(r PayInRecord) PayInRunView {
	return PayInRunView{ID: r.ID, Admin: r.Admin, UserID: r.UserID, Customer: r.Customer, AmountKobo: r.AmountKobo,
		Amount: money.FormatNaira(r.AmountKobo), Reference: r.Reference, Outcome: r.Outcome, CreatedAt: r.CreatedAt,
		SalaryConfirmed: r.SalaryPaymentID != nil}
}

// skipReasons says why a line was skipped, in the words splitting uses.
var skipReasons = map[string]string{
	"skipped_insufficient_funds":      "Not enough left in salary",
	"skipped_nothing_to_allocate":     "Nothing left to allocate",
	"skipped_destination_unavailable": "Wallet or beneficiary was removed",
}

// runStatus mirrors splitting's Status (reporting can't import another
// context): pending while a transfer is in flight, failed when nothing
// landed, partial when something was skipped or came back, else
// successful. The admin salary payments query does the same in SQL.
func runStatus(lines []RunLineRecord) string {
	var landed, missed bool
	for _, l := range lines {
		switch {
		case l.TransferStatus == "pending":
			return "pending"
		case l.Outcome != "allocated", l.TransferStatus == "failed", l.TransferStatus == "reversed":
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
