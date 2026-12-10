package app

import (
	"context"
	"errors"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// ForgotPassword emails a one-hour reset link if the account exists. Like
// Register, it returns nil either way so it can't reveal who has an account.
func (s *Service) ForgotPassword(ctx context.Context, rawEmail string, meta RequestMeta) error {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return ValidationError{Fields: map[string]string{"email": err.Error()}}
	}
	now := s.Now()
	return s.Store.InTx(ctx, func(tx Tx) error {
		send, err := s.throttle(ctx, tx, "forgot_password", email, meta.IP)
		if err != nil || !send {
			return err
		}
		user, _, err := tx.UserByEmail(ctx, email)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		raw, hash, err := domain.NewToken()
		if err != nil {
			return err
		}
		purpose := domain.PurposeResetPassword
		if err := tx.CreateEmailToken(ctx, user.ID, purpose, hash, now, now.Add(purpose.TTL())); err != nil {
			return err
		}
		page := "/reset-password"
		if user.Role == domain.RoleAdmin {
			page = "/admin/reset-password" // admins reset inside the separate admin area
		}
		if err := tx.EnqueueEmail(ctx, EmailJob{
			To: user.Email, ToName: user.FirstName, Template: "reset_password",
			Data: map[string]string{"firstName": user.FirstName, "link": s.BaseURL + page + "?token=" + raw},
		}); err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{Action: "auth.password_reset_requested", TargetType: "user",
			TargetID: user.ID.String(), Meta: meta, At: now})
	})
}

// ResetPassword sets a new password using a reset token, then signs the user
// out everywhere: if an attacker had a session, it dies now.
func (s *Service) ResetPassword(ctx context.Context, rawToken, password, confirm string, meta RequestMeta) error {
	// Validate first, so a typo doesn't burn the single-use token.
	fields := map[string]string{}
	addPasswordErrors(fields, password, confirm)
	if len(fields) > 0 {
		return ValidationError{Fields: fields}
	}
	now := s.Now()
	return s.Store.InTx(ctx, func(tx Tx) error {
		userID, err := tx.ConsumeEmailToken(ctx, domain.HashToken(rawToken), domain.PurposeResetPassword, now)
		if errors.Is(err, ErrNotFound) {
			return ErrInvalidOrExpiredToken
		}
		if err != nil {
			return err
		}
		// Hash only once the token is known good: a bad token costs no CPU.
		phc, err := s.Hasher.Hash(password)
		if err != nil {
			return err
		}
		// Older reset links in the mailbox must stop working too.
		if err := tx.ConsumeUserTokens(ctx, userID, domain.PurposeResetPassword, now); err != nil {
			return err
		}
		if err := tx.SetPassword(ctx, userID, phc, now); err != nil {
			return err
		}
		if err := tx.DeleteUserSessions(ctx, userID); err != nil {
			return err
		}
		// They received the email, so they own the address.
		if err := tx.MarkEmailVerified(ctx, userID, now); err != nil {
			return err
		}
		user, err := tx.UserByID(ctx, userID)
		if err != nil {
			return err
		}
		if err := tx.EnqueueEmail(ctx, EmailJob{
			To: user.Email, ToName: user.FirstName, Template: "password_changed",
			Data: map[string]string{"firstName": user.FirstName},
		}); err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &userID, ActorRole: string(user.Role), Action: "auth.password_reset_completed",
			TargetType: "user", TargetID: userID.String(), Meta: meta, At: now})
	})
}
