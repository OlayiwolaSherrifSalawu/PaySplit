package app

import (
	"context"
	"errors"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/sealed"
)

// KindProvisionAccount must equal payments' job kind (pinned by a test).
// It's repeated here so KYC doesn't depend on the payments context.
const KindProvisionAccount = "payments.provision_account"

// Pass marks for the selfie step. Dojah's docs disagree on the face-match
// threshold (60/80/90), so 80 is our own bar, applied even when Dojah says
// "match".
const (
	MinLivenessProbability = 50
	MinMatchConfidence     = 80
)

// SubmitSelfie runs liveness and face match on one camera frame (FR-04). The
// image is never stored. Passing it is the last mandatory check, so it
// approves the case and queues the salary account, all in one transaction.
func (s *Service) SubmitSelfie(ctx context.Context, a Applicant, idType, number string, jpeg []byte, meta RequestMeta) (View, error) {
	t, errT := domain.ParseIDType(idType)
	num, errN := domain.ValidateIDNumber(number)
	if errT != nil || errN != nil {
		return View{}, ValidationError{Fields: map[string]string{"number": "Enter the same ID you verified"}}
	}

	var out domain.Case
	err := s.Store.InTx(ctx, func(tx Tx) error {
		c, err := tx.GetCaseForUpdate(ctx, a.UserID)
		if errors.Is(err, ErrNotFound) {
			return domain.ErrWrongStep
		}
		if err != nil {
			return err
		}
		if err := c.SelfieOpen(); err != nil {
			return err
		}
		// The face is matched against the photo of the ID given here, so it
		// must be exactly the ID that passed the identity check: compare the
		// keyed fingerprint of the full number, not just the last 4 digits.
		if t != c.IDType || !domain.SameID(domain.Fingerprint(s.IDKey, t, num), c.IDFingerprint) {
			return ValidationError{Fields: map[string]string{"number": "Enter the same ID you verified"}}
		}
		if err := s.underCheckCap(ctx, tx, a.UserID); err != nil {
			return err
		}
		pctx, cancel := context.WithTimeout(ctx, ProviderTimeout) // one deadline for both calls
		defer cancel()
		res, err := s.Selfie.CheckSelfie(pctx, t, num, jpeg)
		if err != nil {
			return err
		}

		now := s.Now()
		reason := selfieFailure(res)
		check := Check{UserID: a.UserID, Kind: "selfie", IDType: t, Outcome: "passed", Reason: reason, At: now,
			Scores: map[string]float64{"livenessProbability": res.LivenessProbability, "matchConfidence": res.MatchConfidence}}
		action := "kyc.selfie_passed"
		if reason == "" {
			err = c.SelfiePassed(now)
		} else {
			check.Outcome, action = "failed", "kyc.selfie_failed"
			err = c.SelfieFailed(reason, now)
		}
		if err != nil {
			return err
		}
		if err := s.finish(ctx, tx, a, c, check, action, meta); err != nil {
			return err
		}
		if c.Status == domain.StatusApproved {
			// The provider needs the full ID number to open the account, and
			// we don't keep it: it rides in the job sealed (AES-GCM) and the
			// job row is deleted once the account exists.
			idSealed, err := sealed.Seal(s.IDKey, num)
			if err != nil {
				return err
			}
			if err := tx.Enqueue(ctx, KindProvisionAccount, map[string]string{
				"userId": a.UserID.String(), "name": a.FirstName + " " + a.LastName, "email": a.Email,
				"idType": string(t), "idSealed": idSealed,
			}); err != nil {
				return err
			}
			if err := s.audit(ctx, tx, a, "kyc.approved", meta, nil); err != nil {
				return err
			}
		}
		out = c
		return nil
	})
	if errors.Is(err, ErrProviderUnavailable) {
		s.recordError(ctx, a, "selfie", t)
		return View{}, err
	}
	if err != nil {
		return View{}, err
	}
	return viewOf(out), nil
}

func selfieFailure(r SelfieResult) string {
	switch {
	case !r.Live || r.LivenessProbability < MinLivenessProbability:
		return "not_live"
	case !r.FaceMatch || r.MatchConfidence < MinMatchConfidence:
		return "face_mismatch"
	}
	return ""
}
