package app

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// ErrWrongPassword is a password change whose current password is wrong.
var ErrWrongPassword = errors.New("identity: current password is wrong")

var phonePattern = regexp.MustCompile(`^\+?[0-9]{10,15}$`)

// changePasswordLimit: 5 attempts per user per 15 minutes, counted whether
// or not they succeed, so a stolen session can't guess the password.
var changePasswordLimit = []window{{length: 15 * time.Minute, limit: 5}}

// UpdateProfile changes the signed-in user's names, and an admin's phone
// (FR-25, FR-33). A customer's phone comes from verification, so it can't
// be changed here.
func (s *Service) UpdateProfile(ctx context.Context, actor domain.User, first, last, phone string, meta RequestMeta) (domain.User, error) {
	fields := map[string]string{}
	first, err := domain.ValidateName(first)
	if err != nil {
		fields["firstName"] = err.Error()
	}
	last, err = domain.ValidateName(last)
	if err != nil {
		fields["lastName"] = err.Error()
	}
	switch {
	case actor.Role != domain.RoleAdmin && phone != "":
		fields["phone"] = "Your phone number is managed in verification"
	case phone != "" && !phonePattern.MatchString(phone):
		fields["phone"] = "Enter a phone number like +2348012345678"
	}
	if len(fields) > 0 {
		return domain.User{}, ValidationError{Fields: fields}
	}
	now := s.Now()
	var u domain.User
	err = s.Store.InTx(ctx, func(tx Tx) error {
		var err error
		u, err = tx.UpdateProfile(ctx, actor.ID, first, last, actor.Role == domain.RoleAdmin, phone, now)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &actor.ID, ActorRole: string(actor.Role), Action: "profile_updated",
			TargetType: "user", TargetID: actor.ID.String(), Meta: meta, At: now})
	})
	return u, err
}

// ChangePassword sets a new password for a signed-in user who knows the
// current one (FR-25). Every other session is signed out, so a session an
// attacker may hold dies now; this one stays. The owner is emailed.
func (s *Service) ChangePassword(ctx context.Context, actor domain.User, sessionID uuid.UUID, current, next, confirm string, meta RequestMeta) error {
	// Count the attempt first, in its own transaction, so it sticks even
	// when the attempt fails.
	if err := s.Store.InTx(ctx, func(tx Tx) error {
		return s.allow(ctx, tx, "change_password", actor.ID.String(), changePasswordLimit)
	}); err != nil {
		return err
	}
	fields := map[string]string{}
	addPasswordErrors(fields, next, confirm)
	if p, ok := fields["password"]; ok {
		delete(fields, "password")
		fields["newPassword"] = p
	}
	if current == "" {
		fields["currentPassword"] = "Enter your current password"
	}
	if len(fields) > 0 {
		return ValidationError{Fields: fields}
	}
	_, phc, err := s.Store.UserByEmail(ctx, actor.Email)
	if err != nil {
		return err
	}
	ok, err := s.Hasher.Verify(phc, current)
	if err != nil {
		return err
	}
	if !ok {
		return ErrWrongPassword
	}
	newPHC, err := s.Hasher.Hash(next)
	if err != nil {
		return err
	}
	now := s.Now()
	return s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.SetPassword(ctx, actor.ID, newPHC, now); err != nil {
			return err
		}
		if err := tx.DeleteOtherSessions(ctx, actor.ID, sessionID); err != nil {
			return err
		}
		if err := tx.EnqueueEmail(ctx, EmailJob{To: actor.Email, ToName: actor.FirstName, Template: "password_changed",
			Data: map[string]string{"firstName": actor.FirstName}}); err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &actor.ID, ActorRole: string(actor.Role), Action: "password_changed",
			TargetType: "user", TargetID: actor.ID.String(), Meta: meta, At: now})
	})
}
