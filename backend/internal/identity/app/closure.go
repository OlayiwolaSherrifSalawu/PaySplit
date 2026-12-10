package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// ClosureCheck says whether a customer may close their account: "" when
// they may, otherwise what they must do first. Identity can't see money,
// so reporting (which reads the ledger and transfers) provides it.
type ClosureCheck func(ctx context.Context, userID uuid.UUID) (blocker string, err error)

// closeAccountLimit: 5 attempts per user per 15 minutes, like a password
// change, so a stolen session can't guess the password here either.
var closeAccountLimit = []window{{length: 15 * time.Minute, limit: 5}}

// CloseAccount closes a customer's own account (FR-25). Only an empty
// account closes: no money in the salary account or any wallet, and no
// transfer still in flight, so nothing is stranded. Nothing is deleted:
// the ledger, payments and audit log are records we must keep. Every
// session ends, sign-in is refused from now on, and the owner is emailed.
func (s *Service) CloseAccount(ctx context.Context, actor domain.User, password string, meta RequestMeta) error {
	if actor.Role != domain.RoleCustomer {
		return ErrForbidden
	}
	if err := s.Store.InTx(ctx, func(tx Tx) error {
		return s.allow(ctx, tx, "close_account", actor.ID.String(), closeAccountLimit)
	}); err != nil {
		return err
	}
	if password == "" {
		return ValidationError{Fields: map[string]string{"password": "Enter your password"}}
	}
	_, phc, err := s.Store.UserByEmail(ctx, actor.Email)
	if err != nil {
		return err
	}
	ok, err := s.Hasher.Verify(phc, password)
	if err != nil {
		return err
	}
	if !ok {
		return ErrWrongPassword
	}
	now := s.Now()
	return s.Store.InTx(ctx, func(tx Tx) error {
		// Check and close under the salary account's lock. Money arriving
		// or leaving takes the same lock, so it either finished before the
		// check (which then sees it) or waits and finds the account closed.
		if err := tx.LockMoney(ctx, actor.ID); err != nil {
			return err
		}
		blocker, err := s.Closure(ctx, actor.ID)
		if err != nil {
			return err
		}
		if blocker != "" {
			return ValidationError{Fields: map[string]string{"account": blocker}}
		}
		if err := tx.CloseUser(ctx, actor.ID, now); err != nil {
			return err
		}
		if err := tx.DeleteUserSessions(ctx, actor.ID); err != nil {
			return err
		}
		if err := tx.EnqueueEmail(ctx, EmailJob{To: actor.Email, ToName: actor.FirstName, Template: "account_closed",
			Data: map[string]string{"firstName": actor.FirstName}}); err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &actor.ID, ActorRole: string(actor.Role), Action: "account_closed",
			TargetType: "user", TargetID: actor.ID.String(), Meta: meta, At: now})
	})
}

// IsClosed reports whether a user closed their account, so other parts
// (an admin's pay-in) can refuse them.
func (s *Service) IsClosed(ctx context.Context, id uuid.UUID) (bool, error) {
	u, err := s.Store.UserByID(ctx, id)
	if err != nil {
		return false, err
	}
	return u.Closed(), nil
}
