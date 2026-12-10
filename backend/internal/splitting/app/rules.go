package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/money"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/domain"
)

// RuleInput is what the customer sends. On update the destination is
// ignored: a rule's destination never changes (delete and re-create).
type RuleInput struct {
	Name            string    `json:"name"`
	DestinationType string    `json:"destinationType"`
	DestinationID   uuid.UUID `json:"destinationId"`
	AmountKind      string    `json:"amountKind"`
	Amount          string    `json:"amount"`
	Percent         string    `json:"percent"`
	Priority        int       `json:"priority"`
}

// RuleView is a rule as the customer sees it.
type RuleView struct {
	ID                  uuid.UUID `json:"id"`
	Name                string    `json:"name"`
	DestinationCategory string    `json:"destinationCategory"`
	DestinationType     string    `json:"destinationType"`
	DestinationID       uuid.UUID `json:"destinationId"`
	DestinationLabel    string    `json:"destinationLabel"`
	DestinationActive   bool      `json:"destinationActive"`
	AmountKind          string    `json:"amountKind"`
	AmountKobo          int64     `json:"amountKobo,omitempty"`
	Amount              string    `json:"amount,omitempty"`
	PercentBps          int64     `json:"percentBps,omitempty"`
	Percent             string    `json:"percent,omitempty"`
	Priority            int       `json:"priority"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"createdAt"`
}

func view(r Rule) RuleView {
	v := RuleView{ID: r.ID, Name: r.Name, DestinationCategory: r.DestinationCategory, DestinationType: r.DestinationType, DestinationID: r.DestinationID, DestinationLabel: r.Label,
		DestinationActive: r.DestinationActive, AmountKind: string(r.Kind), Priority: r.Priority, Status: r.Status, CreatedAt: r.CreatedAt}
	if r.Kind == domain.Fixed {
		v.AmountKobo, v.Amount = r.AmountKobo, money.FormatNaira(r.AmountKobo)
	} else {
		v.PercentBps, v.Percent = r.PercentBps, FormatPercent(r.PercentBps)
	}
	return v
}

// FormatPercent shows basis points the way the customer typed them:
// 1250 → "12.5", 5000 → "50", 3333 → "33.33".
func FormatPercent(bps int64) string {
	whole, frac := bps/100, bps%100
	switch {
	case frac == 0:
		return fmt.Sprint(whole)
	case frac%10 == 0:
		return fmt.Sprintf("%d.%d", whole, frac/10)
	default:
		return fmt.Sprintf("%d.%02d", whole, frac)
	}
}

// MaxPriority is the lowest priority (FR-15: 1 is highest, 10 lowest).
const MaxPriority = 10

// ruleName trims and collapses spaces; 1-60 characters, no control characters.
func ruleName(raw string) (string, bool) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return "", false
	}
	for _, c := range name {
		if unicode.IsControl(c) {
			return "", false
		}
	}
	return name, true
}

// amountOf validates the editable part of a rule (name, kind, amount or
// percent, priority) into r, adding a message per bad field to fields.
func amountOf(in RuleInput, r *NewRule, fields map[string]string) {
	name, ok := ruleName(in.Name)
	if !ok {
		fields["name"] = "Give the rule a name of up to 60 characters"
	}
	r.Name = name
	switch domain.AmountKind(in.AmountKind) {
	case domain.Fixed:
		kobo, err := money.ParseNaira(in.Amount)
		if err != nil {
			fields["amount"] = "Enter an amount in naira above 0, like 5000 or 5000.50"
		}
		r.Kind, r.AmountKobo = domain.Fixed, kobo
	case domain.Percent:
		bps, err := domain.ParsePercent(in.Percent)
		if err != nil {
			fields["percent"] = err.Error()
		}
		r.Kind, r.PercentBps = domain.Percent, bps
	default:
		fields["amountKind"] = "Choose a fixed amount or a percentage"
	}
	if in.Priority < 1 || in.Priority > MaxPriority {
		fields["priority"] = "Priority must be a whole number from 1 (first) to 10 (last)"
	}
	r.Priority = in.Priority
}

func (s *Service) ListRules(ctx context.Context, userID uuid.UUID) ([]RuleView, error) {
	rules, err := s.Store.Rules(ctx, userID, false)
	if err != nil {
		return nil, err
	}
	out := make([]RuleView, 0, len(rules))
	for _, r := range rules {
		out = append(out, view(r))
	}
	return out, nil
}

// CreateRule saves a draft rule. Drafts are configuration, so no KYC is
// needed; activating is the guarded step.
func (s *Service) CreateRule(ctx context.Context, userID uuid.UUID, in RuleInput) (RuleView, error) {
	fields := map[string]string{}
	r := NewRule{DestinationType: in.DestinationType, DestinationID: in.DestinationID}
	if in.DestinationType != DestWallet && in.DestinationType != DestBeneficiary {
		fields["destinationType"] = "Choose a wallet or a beneficiary"
	}
	amountOf(in, &r, fields)
	if len(fields) > 0 {
		return RuleView{}, ValidationError{Fields: fields}
	}
	var out Rule
	err := s.Store.InTx(ctx, func(tx Tx) error {
		_, active, err := tx.Destination(ctx, userID, in.DestinationType, in.DestinationID)
		if errors.Is(err, ErrNotFound) || (err == nil && !active) {
			return ValidationError{Fields: map[string]string{"destinationId": "Choose one of your wallets or beneficiaries"}}
		}
		if err != nil {
			return err
		}
		id, err := tx.InsertRule(ctx, userID, r)
		if err != nil {
			return err
		}
		if out, err = tx.Rule(ctx, userID, id); err != nil {
			return err
		}
		return tx.Audit(ctx, userID, "rule.created", id, auditOf(out))
	})
	return view(out), err
}

// UpdateRule changes the amount and priority. Status is kept.
func (s *Service) UpdateRule(ctx context.Context, userID, id uuid.UUID, in RuleInput) (RuleView, error) {
	fields := map[string]string{}
	var r NewRule
	amountOf(in, &r, fields)
	if len(fields) > 0 {
		return RuleView{}, ValidationError{Fields: fields}
	}
	var out Rule
	err := s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockRule(ctx, userID, id); err != nil {
			return err
		}
		if err := tx.UpdateRule(ctx, userID, id, r); err != nil {
			return err
		}
		var err error
		if out, err = tx.Rule(ctx, userID, id); err != nil {
			return err
		}
		return tx.Audit(ctx, userID, "rule.updated", id, auditOf(out))
	})
	return view(out), err
}

// SetStatus activates or pauses a rule. A rule can only be activated while
// its destination still exists.
func (s *Service) SetStatus(ctx context.Context, userID, id uuid.UUID, status string) (RuleView, error) {
	if status != StatusActive && status != StatusPaused {
		return RuleView{}, ValidationError{Fields: map[string]string{"status": "Status must be active or paused"}}
	}
	var out Rule
	err := s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.LockRule(ctx, userID, id); err != nil {
			return err
		}
		r, err := tx.Rule(ctx, userID, id)
		if err != nil {
			return err
		}
		if status == StatusActive && !r.DestinationActive {
			return ErrDestinationUnavailable
		}
		if err := tx.SetRuleStatus(ctx, userID, id, status); err != nil {
			return err
		}
		if out, err = tx.Rule(ctx, userID, id); err != nil {
			return err
		}
		return tx.Audit(ctx, userID, map[string]string{StatusActive: "rule.activated", StatusPaused: "rule.paused"}[status], id, auditOf(out))
	})
	return view(out), err
}

// DeleteRule is soft: past split lines still point at the rule.
func (s *Service) DeleteRule(ctx context.Context, userID, id uuid.UUID) error {
	return s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.DeleteRule(ctx, userID, id); err != nil {
			return err
		}
		return tx.Audit(ctx, userID, "rule.deleted", id, nil)
	})
}

// auditOf is what the audit log keeps about a rule: what it pays, and when.
func auditOf(r Rule) map[string]any {
	return map[string]any{"destination": r.DestinationType, "destinationId": r.DestinationID, "kind": string(r.Kind),
		"amountKobo": r.AmountKobo, "percentBps": r.PercentBps, "priority": r.Priority}
}

// Rule is one of the customer's rules, for the rule page (FR-17).
func (s *Service) Rule(ctx context.Context, userID, id uuid.UUID) (RuleView, error) {
	r, err := s.Store.Rule(ctx, userID, id)
	if err != nil {
		return RuleView{}, err
	}
	return view(r), nil
}

// RuleRun is one execution of a rule as the customer sees it.
type RuleRun struct {
	ExecutionID         uuid.UUID  `json:"executionId"`
	CreatedAt           time.Time  `json:"createdAt"`
	Trigger             string     `json:"trigger"`
	RequestedKobo       int64      `json:"requestedKobo"`
	Requested           string     `json:"requested"`
	AllocatedKobo       int64      `json:"allocatedKobo"`
	Allocated           string     `json:"allocated"`
	AvailableBeforeKobo int64      `json:"availableBeforeKobo"`
	AvailableBefore     string     `json:"availableBefore"`
	Outcome             string     `json:"outcome"`
	Reason              string     `json:"reason"` // "" when allocated
	TransferStatus      string     `json:"transferStatus,omitempty"`
	EntryID             *uuid.UUID `json:"entryId"` // the ledger entry, i.e. the transaction to open
}

// RuleHistory is the rule's last 20 executions (FR-17), each with what was
// left when its turn came (FR-19).
func (s *Service) RuleHistory(ctx context.Context, userID, id uuid.UUID) ([]RuleRun, error) {
	if _, err := s.Store.Rule(ctx, userID, id); err != nil {
		return nil, err
	}
	recs, err := s.Store.RuleRuns(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	out := make([]RuleRun, 0, len(recs))
	for _, r := range recs {
		out = append(out, RuleRun{ExecutionID: r.ExecutionID, CreatedAt: r.CreatedAt, Trigger: r.Trigger,
			RequestedKobo: r.Requested, Requested: money.FormatNaira(r.Requested),
			AllocatedKobo: r.Allocated, Allocated: money.FormatNaira(r.Allocated),
			AvailableBeforeKobo: r.AvailableBefore, AvailableBefore: money.FormatNaira(r.AvailableBefore),
			Outcome: string(r.Outcome), Reason: Reason(r.Outcome), TransferStatus: r.TransferStatus, EntryID: r.EntryID})
	}
	return out, nil
}

// Reason explains a skipped line in words; "" for an allocated one.
func Reason(o domain.Outcome) string {
	switch o {
	case domain.SkippedInsufficientFunds:
		return "Not enough left in salary"
	case domain.SkippedNothingToAllocate:
		return "Nothing left to allocate"
	case domain.SkippedDestinationUnavailable:
		return "Wallet or beneficiary was removed"
	}
	return ""
}
