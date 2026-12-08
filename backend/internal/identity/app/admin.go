package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// CreateAdmin makes a verified administrator. There is deliberately no HTTP
// route for this: only someone holding the database credentials can run the
// cmd/admin tool that calls it.
func (s *Service) CreateAdmin(ctx context.Context, first, last, email, password string) (domain.User, error) {
	first, last, email, err := validateRegistration(RegisterInput{
		FirstName: first, LastName: last, Email: email, Password: password, ConfirmPassword: password,
	})
	if err != nil {
		return domain.User{}, err
	}
	phc, err := s.Hasher.Hash(password)
	if err != nil {
		return domain.User{}, err
	}
	now := s.Now()
	var admin domain.User
	err = s.Store.InTx(ctx, func(tx Tx) error {
		admin, err = tx.CreateAdmin(ctx, NewUser{FirstName: first, LastName: last, Email: email, PasswordHash: phc, At: now})
		if err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{Action: "admin.created", TargetType: "user", TargetID: admin.ID.String(),
			Metadata: map[string]any{"via": "cli"}, At: now})
	})
	return admin, err
}

// CustomerByEmail finds a customer for an admin tool (the simulated pay-in).
// Admins and unknown or malformed emails are all ErrNotFound.
func (s *Service) CustomerByEmail(ctx context.Context, rawEmail string) (domain.User, error) {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return domain.User{}, ErrNotFound
	}
	u, _, err := s.Store.UserByEmail(ctx, email)
	if err != nil {
		return domain.User{}, err
	}
	if u.Role != domain.RoleCustomer {
		return domain.User{}, ErrNotFound
	}
	return u, nil
}

// AuditAdminView records that an admin opened a customer's details
// (FR-29). Reporting calls it through a port before answering, so a view
// that can't be logged isn't shown.
func (s *Service) AuditAdminView(ctx context.Context, adminID, userID uuid.UUID, meta RequestMeta) error {
	return s.Store.InTx(ctx, func(tx Tx) error {
		return tx.Audit(ctx, AuditEvent{ActorUserID: &adminID, ActorRole: string(domain.RoleAdmin), Action: "admin_viewed_user",
			TargetType: "user", TargetID: userID.String(), Meta: meta, At: s.Now()})
	})
}
