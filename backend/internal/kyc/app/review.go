package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// RequestReview is a rejected customer asking support to look again (FR-05).
func (s *Service) RequestReview(ctx context.Context, a Applicant, meta RequestMeta) (View, error) {
	return s.review(ctx, a.UserID, (*domain.Case).RequestReview, AuditEvent{Action: "kyc.review_requested", Meta: meta})
}

// Reverify is an admin asking a customer to verify again (FR-05): after a
// rejection or a review, or when an approval is in doubt.
func (s *Service) Reverify(ctx context.Context, adminID, userID uuid.UUID, meta RequestMeta) (View, error) {
	return s.review(ctx, userID, (*domain.Case).Reverify, AuditEvent{Action: "kyc.reverification_required", AdminID: adminID, Meta: meta})
}

// DeclineReview is an admin leaving a rejection as it was.
func (s *Service) DeclineReview(ctx context.Context, adminID, userID uuid.UUID, meta RequestMeta) (View, error) {
	return s.review(ctx, userID, (*domain.Case).DeclineReview, AuditEvent{Action: "kyc.review_declined", AdminID: adminID, Meta: meta})
}

// review changes the case under its row lock, with the audit row and the
// customer's notice in the same transaction.
func (s *Service) review(ctx context.Context, userID uuid.UUID, change func(*domain.Case) error, e AuditEvent) (View, error) {
	var out domain.Case
	err := s.Store.InTx(ctx, func(tx Tx) error {
		c, err := tx.GetCaseForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		if err := change(&c); err != nil {
			return err
		}
		now := s.Now()
		if err := tx.SaveCase(ctx, c, now); err != nil {
			return err
		}
		e.UserID, e.At = userID, now
		if err := tx.Audit(ctx, e); err != nil {
			return err
		}
		first, email, err := tx.Contact(ctx, userID)
		if err != nil {
			return err
		}
		out = c
		return notifyResult(ctx, tx, Applicant{UserID: userID, FirstName: first, Email: email}, c, now.Unix())
	})
	if err != nil {
		return View{}, err
	}
	return viewOf(out), nil
}
