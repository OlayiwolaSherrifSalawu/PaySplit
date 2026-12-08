package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/sealed"
)

// HandleProvisionJob creates the customer's salary account (FR-07). It runs
// from the job queue, which delivers at least once, so it must be safe to
// run twice: an existing account ends the job, and the provider itself
// refuses a second account for the same reference (our user ID).
func (s *Service) HandleProvisionJob(ctx context.Context, payload json.RawMessage) error {
	var job ProvisionAccountJob
	if err := json.Unmarshal(payload, &job); err != nil {
		return fmt.Errorf("payments: provision payload: %w", err)
	}
	userID, err := uuid.Parse(job.UserID)
	if err != nil {
		return fmt.Errorf("payments: provision payload: bad user id")
	}
	if _, err := s.Store.VirtualAccount(ctx, userID); err == nil {
		return nil // already done (a retry, or a duplicate job)
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	if job.IDSealed == "" {
		// Queued before M3: there is no ID to open an account with. Failing
		// (instead of silently succeeding) leaves a dead job to act on.
		return fmt.Errorf("payments: provision job for %s has no sealed ID", userID)
	}
	number, err := sealed.Open(s.SealKey, job.IDSealed)
	if err != nil {
		return fmt.Errorf("payments: provision job for %s: %w", userID, err)
	}
	va, err := s.Provider.ReserveAccount(ctx, ReserveRequest{
		Reference: userID.String(), Name: job.Name, Email: job.Email, IDType: job.IDType, IDNumber: number,
	})
	if err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.SaveVirtualAccount(ctx, userID, va, s.Now()); err != nil {
			return err
		}
		_, err := tx.SalaryAccountID(ctx, userID) // the ledger account, ready for the first salary
		return err
	})
}
