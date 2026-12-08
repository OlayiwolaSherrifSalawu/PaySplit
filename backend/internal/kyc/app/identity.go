package app

import (
	"context"
	"errors"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// SubmitIdentity checks a BVN or NIN against the registered name and the
// date of birth typed now (FR-04). Input is validated before any provider
// call; a provider outage leaves the case untouched.
func (s *Service) SubmitIdentity(ctx context.Context, a Applicant, idType, number, dob string, meta RequestMeta) (View, error) {
	t, num, born, err := s.validateIdentity(idType, number, dob)
	if err != nil {
		return View{}, err
	}

	var out domain.Case
	err = s.Store.InTx(ctx, func(tx Tx) error {
		// The row lock serialises simultaneous submissions for this user,
		// so each one sees the attempts the other used.
		c, err := tx.GetCaseForUpdate(ctx, a.UserID)
		if errors.Is(err, ErrNotFound) {
			return domain.ErrWrongStep // no profile yet
		}
		if err != nil {
			return err
		}
		if err := c.IdentityOpen(); err != nil {
			return err
		}
		if err := s.underCheckCap(ctx, tx, a.UserID); err != nil {
			return err
		}
		now := s.Now()
		fp := domain.Fingerprint(s.IDKey, t, num)
		// One ID verifies one account. A duplicate fails without calling
		// Dojah, and counts as an attempt so it can't be used to probe.
		inUse, err := tx.FingerprintInUse(ctx, fp, a.UserID)
		if err != nil {
			return err
		}
		if inUse {
			if err := c.IdentityFailed("id_in_use", now); err != nil {
				return err
			}
			check := Check{UserID: a.UserID, Kind: "identity", IDType: t, Outcome: "failed", Reason: "id_in_use", At: now}
			if err := s.finish(ctx, tx, a, c, check, "kyc.identity_failed", meta); err != nil {
				return err
			}
			out = c
			return nil
		}
		pctx, cancel := context.WithTimeout(ctx, ProviderTimeout)
		defer cancel()
		res, err := s.IDV.VerifyIdentity(pctx, t, num, a.FirstName, a.LastName, born)
		if err != nil {
			return err // rolls back: nothing about the case changes
		}

		reason := identityFailure(res)
		check := Check{UserID: a.UserID, Kind: "identity", IDType: t, Outcome: "passed", Reason: reason, At: now}
		action := "kyc.identity_passed"
		if reason == "" {
			err = c.IdentityPassed(t, num[len(num)-4:], fp, now)
		} else {
			check.Outcome, action = "failed", "kyc.identity_failed"
			err = c.IdentityFailed(reason, now)
		}
		if err != nil {
			return err
		}
		if err := s.finish(ctx, tx, a, c, check, action, meta); err != nil {
			return err
		}
		out = c
		return nil
	})
	if errors.Is(err, ErrProviderUnavailable) {
		s.recordError(ctx, a, "identity", t)
		return View{}, err
	}
	if err != nil {
		return View{}, err
	}
	return viewOf(out), nil
}

// finish saves the case, its check and the audit trail in the caller's
// transaction, adding "kyc.rejected" when this attempt used the last try.
func (s *Service) finish(ctx context.Context, tx Tx, a Applicant, c domain.Case, check Check, action string, meta RequestMeta) error {
	if err := tx.SaveCase(ctx, c, check.At); err != nil {
		return err
	}
	if err := tx.RecordCheck(ctx, check); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, a, action, meta, map[string]any{"idType": string(check.IDType), "reason": check.Reason}); err != nil {
		return err
	}
	if err := notifyResult(ctx, tx, a, c, check.At.Unix()); err != nil {
		return err
	}
	if c.Status == domain.StatusRejected {
		return s.audit(ctx, tx, a, "kyc.rejected", meta, nil)
	}
	return nil
}

// recordError logs a provider error as a check, in its own transaction,
// after the main one rolled back. Best effort: the user still gets a 503.
// WithoutCancel: if the client hung up mid-call the request context is
// cancelled, but the paid call happened and must count toward the cap.
func (s *Service) recordError(ctx context.Context, a Applicant, kind string, t domain.IDType) {
	_ = s.Store.RecordCheck(context.WithoutCancel(ctx), Check{UserID: a.UserID, Kind: kind, IDType: t, Outcome: "error", Reason: "provider_unavailable", At: s.Now()})
}

// identityFailure is the reason shown to the user, or "" when everything
// matches. It names the part that failed, never the record's values.
func identityFailure(r IdentityResult) string {
	switch {
	case !r.Found:
		return "not_found"
	case !r.FirstNameMatch || !r.LastNameMatch:
		return "name_mismatch"
	case !r.DOBMatch:
		return "dob_mismatch"
	}
	return ""
}

func (s *Service) validateIdentity(idType, number, dob string) (domain.IDType, string, time.Time, error) {
	fields := map[string]string{}
	t, err := domain.ParseIDType(idType)
	if err != nil {
		fields["idType"] = err.Error()
	}
	num, err := domain.ValidateIDNumber(number)
	if err != nil {
		fields["number"] = err.Error()
	}
	born, err := time.Parse("2006-01-02", dob) // rejects impossible dates like 2026-02-30
	switch {
	case err != nil:
		fields["dob"] = "Enter your date of birth"
	case born.After(s.Now()):
		fields["dob"] = "Date of birth can't be in the future"
	}
	if len(fields) > 0 {
		return "", "", time.Time{}, ValidationError{Fields: fields}
	}
	return t, num, born, nil
}
