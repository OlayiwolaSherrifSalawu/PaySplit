package kyc_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

// rejected is a customer who used up every identity attempt.
func (e *env) rejected(t *testing.T) app.Applicant {
	t.Helper()
	a := e.profiled(t)
	e.idv.result = app.IdentityResult{}
	for range domain.MaxAttempts {
		if _, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta); err != nil {
			t.Fatal(err)
		}
	}
	e.idv.result = allMatch
	return a
}

// FR-05: a rejected customer asks for a review, and an admin lets them
// verify again, from the start and with fresh attempts.
func TestReviewThenReverify(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	a := e.rejected(t)
	admin := uuid.New()

	v, err := e.svc.RequestReview(ctx, a, meta)
	if err != nil || v.Status != "pending_review" || v.NextStep != "wait" {
		t.Fatalf("review = %+v, %v", v, err)
	}
	if _, err := e.svc.SubmitIdentity(ctx, a, "nin", nin, dob, meta); !errors.Is(err, domain.ErrCaseClosed) {
		t.Fatalf("submitting during a review: %v", err)
	}
	v, err = e.svc.Reverify(ctx, admin, a.UserID, meta)
	if err != nil || v.Status != "reverification_required" || v.NextStep != "identity" || v.AttemptsLeft != domain.MaxAttempts || v.LastFailure != "" {
		t.Fatalf("reverify = %+v, %v", v, err)
	}
	if e.audits(t, a, "kyc.review_requested") != 1 {
		t.Fatal("no kyc.review_requested audit")
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE action = 'kyc.reverification_required' AND target_id = $1 AND actor_user_id = $2 AND actor_role = 'admin'`, a.UserID.String(), admin); n != 1 {
		t.Fatalf("admin audit rows = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.notify' AND payload->>'userId' = $1 AND payload->>'key' LIKE '%reverification_required%' AND payload->'email'->>'to' = $2`, a.UserID.String(), a.Email); n != 1 {
		t.Fatalf("notices = %d", n)
	}
	// And they can finish.
	if _, err := e.svc.SubmitIdentity(ctx, a, "nin", nin, dob, meta); err != nil {
		t.Fatal(err)
	}
	if v, err := e.svc.SubmitSelfie(ctx, a, "nin", nin, jpeg, meta); err != nil || v.Status != "approved" {
		t.Fatalf("finished = %+v, %v", v, err)
	}
}

// An approved customer who must verify again can't move money until they do.
func TestReverifyApprovedBlocksMoney(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	a := e.identified(t)
	if _, err := e.svc.SubmitSelfie(ctx, a, "nin", nin, jpeg, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Reverify(ctx, uuid.New(), a.UserID, meta); err != nil {
		t.Fatal(err)
	}
	d, err := e.svc.CheckEligibility(ctx, a.UserID, app.ActionRunSplit)
	if err != nil || d.Allowed || d.NextStep != "identity" {
		t.Fatalf("eligibility = %+v, %v", d, err)
	}
	// The ID stays theirs meanwhile: nobody else can claim it.
	other := e.profiled(t)
	if v, err := e.svc.SubmitIdentity(ctx, other, "nin", nin, dob, meta); err != nil || v.LastFailure != "id_in_use" {
		t.Fatalf("another customer claimed the ID: %+v, %v", v, err)
	}
}

func TestDeclineReview(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	a := e.rejected(t)
	if _, err := e.svc.RequestReview(ctx, a, meta); err != nil {
		t.Fatal(err)
	}
	v, err := e.svc.DeclineReview(ctx, uuid.New(), a.UserID, meta)
	if err != nil || v.Status != "rejected" || v.NextStep != "support" {
		t.Fatalf("declined = %+v, %v", v, err)
	}
}

// Each change is only allowed from the statuses it makes sense in.
func TestReviewWrongStatus(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	a := e.profiled(t) // in progress
	if _, err := e.svc.RequestReview(ctx, a, meta); !errors.Is(err, domain.ErrNotReviewable) {
		t.Errorf("review: %v", err)
	}
	if _, err := e.svc.Reverify(ctx, uuid.New(), a.UserID, meta); !errors.Is(err, domain.ErrNotReviewable) {
		t.Errorf("reverify: %v", err)
	}
	if _, err := e.svc.DeclineReview(ctx, uuid.New(), a.UserID, meta); !errors.Is(err, domain.ErrNotReviewable) {
		t.Errorf("decline: %v", err)
	}
	if _, err := e.svc.Reverify(ctx, uuid.New(), uuid.New(), meta); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}
