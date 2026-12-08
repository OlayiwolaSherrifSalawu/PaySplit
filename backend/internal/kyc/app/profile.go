package app

import (
	"context"
	"errors"
	"strings"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// SaveProfile records country and phone (FR-03), creating the case on first
// save. It can be edited until verification finishes.
func (s *Service) SaveProfile(ctx context.Context, a Applicant, country, phone string, meta RequestMeta) (View, error) {
	country = strings.ToUpper(strings.TrimSpace(country))
	e164, err := domain.NormalizePhone(country, phone)
	switch {
	case errors.Is(err, domain.ErrUnsupportedCountry):
		return View{}, ValidationError{Fields: map[string]string{"country": err.Error()}}
	case err != nil:
		return View{}, ValidationError{Fields: map[string]string{"phone": err.Error()}}
	}

	var out domain.Case
	err = s.Store.InTx(ctx, func(tx Tx) error {
		c, err := tx.GetCaseForUpdate(ctx, a.UserID)
		if errors.Is(err, ErrNotFound) {
			c, err = newCase(a.UserID), nil
		}
		if err != nil {
			return err
		}
		if err := c.SaveProfile(country, e164, s.Now()); err != nil {
			return err
		}
		if err := tx.SaveCase(ctx, c, s.Now()); err != nil {
			return err
		}
		out = c
		return s.audit(ctx, tx, a, "kyc.profile_saved", meta, map[string]any{"country": country})
	})
	if err != nil {
		return View{}, err
	}
	return viewOf(out), nil
}
