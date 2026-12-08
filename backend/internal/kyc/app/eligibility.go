package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// Action is a restricted financial action (PRD FR-06).
type Action string

const (
	ActionActivateRule   Action = "activate_rule"
	ActionRunSplit       Action = "run_split"
	ActionTransferOut    Action = "transfer_out"
	ActionWalletToSalary Action = "wallet_to_salary"
	ActionReceiveSalary  Action = "receive_salary"
)

// Decision says whether the action is allowed and, if not, what to do next.
type Decision struct {
	Allowed  bool
	Reason   string
	NextStep string
}

// CheckEligibility is the ONE place that decides whether a customer may
// perform a restricted action. Every money route calls it on the server, so
// a direct API request can't skip it. KYC approval is necessary, not
// sufficient: balance and limit checks come after it (M3/M4).
func (s *Service) CheckEligibility(ctx context.Context, userID uuid.UUID, _ Action) (Decision, error) {
	c, err := s.Store.GetCase(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		c, err = newCase(userID), nil
	}
	if err != nil {
		return Decision{}, err
	}
	if c.Status == domain.StatusApproved {
		return Decision{Allowed: true}, nil
	}
	return Decision{Reason: "Verify your identity to use this feature.", NextStep: c.NextStep()}, nil
}
