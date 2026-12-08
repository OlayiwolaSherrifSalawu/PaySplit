package app

import (
	"context"
	"errors"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

type RegisterInput struct {
	FirstName, LastName, Email, Password, ConfirmPassword string
}

// Register creates an unverified customer and queues a verification email.
//
// It returns nil whether or not the email was already registered, so the
// response can't be used to discover who has an account. Instead, the
// existing owner gets an "already registered" email.
func (s *Service) Register(ctx context.Context, in RegisterInput, meta RequestMeta) error {
	first, last, email, err := validateRegistration(in)
	if err != nil {
		return err
	}
	now := s.Now()

	return s.Store.InTx(ctx, func(tx Tx) error {
		// Throttle BEFORE hashing: the hash is the expensive part (~40 ms of
		// CPU and 19 MiB), so a throttled request must not cost one.
		send, err := s.throttle(ctx, tx, "register", email, meta.IP)
		if err != nil {
			return err
		}
		// We hash even for duplicates so both paths take the same time.
		phc, err := s.Hasher.Hash(in.Password)
		if err != nil {
			return err
		}
		user, created, err := tx.CreateUser(ctx, NewUser{FirstName: first, LastName: last, Email: email, PasswordHash: phc, At: now})
		if err != nil {
			return err
		}
		if !created {
			if send {
				area := "" // admins sign in and reset inside the separate admin area
				if user.Role == domain.RoleAdmin {
					area = "/admin"
				}
				if err := tx.EnqueueEmail(ctx, EmailJob{
					To: user.Email, ToName: user.FirstName, Template: "already_registered",
					Data: map[string]string{"firstName": user.FirstName,
						"loginLink": s.BaseURL + area + "/login", "resetLink": s.BaseURL + area + "/forgot-password"},
				}); err != nil {
					return err
				}
			}
			return tx.Audit(ctx, AuditEvent{Action: "user.register_duplicate", TargetType: "user", TargetID: user.ID.String(),
				Meta: meta, At: now, Metadata: suppressed(send)})
		}
		if send {
			if err := s.sendVerification(ctx, tx, user); err != nil {
				return err
			}
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &user.ID, ActorRole: string(user.Role), Action: "user.registered",
			TargetType: "user", TargetID: user.ID.String(), Meta: meta, At: now, Metadata: suppressed(send)})
	})
}

// sendVerification creates a fresh single-use token and queues the email.
func (s *Service) sendVerification(ctx context.Context, tx Tx, user domain.User) error {
	raw, hash, err := domain.NewToken()
	if err != nil {
		return err
	}
	purpose := domain.PurposeVerifyEmail
	now := s.Now()
	if err := tx.CreateEmailToken(ctx, user.ID, purpose, hash, now, now.Add(purpose.TTL())); err != nil {
		return err
	}
	return tx.EnqueueEmail(ctx, EmailJob{
		To: user.Email, ToName: user.FirstName, Template: "verify_email",
		Data: map[string]string{"firstName": user.FirstName, "link": s.BaseURL + "/verify-email?token=" + raw},
	})
}

func validateRegistration(in RegisterInput) (first, last, email string, err error) {
	fields := map[string]string{}
	var ferr error
	if first, ferr = domain.ValidateName(in.FirstName); ferr != nil {
		fields["firstName"] = ferr.Error()
	}
	if last, ferr = domain.ValidateName(in.LastName); ferr != nil {
		fields["lastName"] = ferr.Error()
	}
	if email, ferr = domain.NormalizeEmail(in.Email); ferr != nil {
		fields["email"] = ferr.Error()
	}
	addPasswordErrors(fields, in.Password, in.ConfirmPassword)
	if len(fields) > 0 {
		return "", "", "", ValidationError{Fields: fields}
	}
	return first, last, email, nil
}

// addPasswordErrors is shared by Register and ResetPassword.
func addPasswordErrors(fields map[string]string, password, confirm string) {
	if err := domain.ValidatePassword(password); err != nil {
		fields["password"] = err.Error()
	}
	switch {
	case confirm == "":
		fields["confirmPassword"] = "Confirm your password"
	case confirm != password:
		fields["confirmPassword"] = "Passwords do not match"
	}
}

// VerifyEmail consumes a verification token and marks the email verified.
func (s *Service) VerifyEmail(ctx context.Context, rawToken string, meta RequestMeta) error {
	now := s.Now()
	return s.Store.InTx(ctx, func(tx Tx) error {
		userID, err := tx.ConsumeEmailToken(ctx, domain.HashToken(rawToken), domain.PurposeVerifyEmail, now)
		if errors.Is(err, ErrNotFound) {
			return ErrInvalidOrExpiredToken
		}
		if err != nil {
			return err
		}
		user, err := tx.UserByID(ctx, userID)
		if err != nil {
			return err
		}
		if err := tx.MarkEmailVerified(ctx, userID, now); err != nil {
			return err
		}
		// FR-24: welcome them once, on the first verification only (a
		// second unused link still verifies, but welcomes nobody).
		if !user.EmailVerified() {
			if err := tx.EnqueueEmail(ctx, EmailJob{To: user.Email, ToName: user.FirstName, Template: "welcome",
				Data: map[string]string{"firstName": user.FirstName}}); err != nil {
				return err
			}
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &userID, ActorRole: string(domain.RoleCustomer), Action: "user.email_verified",
			TargetType: "user", TargetID: userID.String(), Meta: meta, At: now})
	})
}

// ResendVerification queues a new verification email if the account exists
// and isn't verified yet. It returns nil either way (no enumeration), unless
// rate limited, and the limit applies whether or not the account exists.
func (s *Service) ResendVerification(ctx context.Context, rawEmail string, meta RequestMeta) error {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return ValidationError{Fields: map[string]string{"email": err.Error()}}
	}
	return s.Store.InTx(ctx, func(tx Tx) error {
		send, err := s.throttle(ctx, tx, "resend_verification", email, meta.IP)
		if err != nil || !send {
			return err
		}
		user, _, err := tx.UserByEmail(ctx, email)
		if errors.Is(err, ErrNotFound) || (err == nil && user.EmailVerified()) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.sendVerification(ctx, tx, user); err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &user.ID, ActorRole: string(user.Role), Action: "user.verification_resent",
			TargetType: "user", TargetID: user.ID.String(), Meta: meta, At: s.Now()})
	})
}

// suppressed notes in the audit log when the inbox cap stopped an email.
func suppressed(sent bool) map[string]any {
	if sent {
		return nil
	}
	return map[string]any{"emailSuppressed": true}
}
