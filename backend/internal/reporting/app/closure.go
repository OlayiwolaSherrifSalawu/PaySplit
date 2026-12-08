package app

import (
	"context"

	"github.com/google/uuid"
)

// ClosureBlocker is identity's ClosureCheck (FR-25): "" when the customer
// may close their account, otherwise what they must do first. Money left
// in the salary account or a wallet would be stranded; a transfer in
// flight may still come back to them.
func (s *Service) ClosureBlocker(ctx context.Context, userID uuid.UUID) (string, error) {
	balance, pending, err := s.Store.ClosureState(ctx, userID)
	switch {
	case err != nil:
		return "", err
	case balance != 0:
		return "Move the money out of your wallets and salary account first", nil
	case pending > 0:
		return "Wait for your transfers in progress to finish", nil
	}
	return "", nil
}
