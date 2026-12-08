package kyc_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/shared/sealed"
)

var jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10}

// identified returns a customer whose NIN step has passed.
func (e *env) identified(t *testing.T) app.Applicant {
	t.Helper()
	a := e.profiled(t)
	if _, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSelfiePassApprovesAndQueuesProvision(t *testing.T) {
	e := newEnv(t)
	a := e.identified(t)
	v, err := e.svc.SubmitSelfie(context.Background(), a, "nin", nin, jpeg, meta)
	if err != nil || v.Status != "approved" || v.NextStep != "done" {
		t.Fatalf("view = %+v, %v", v, err)
	}
	var payload []byte
	if err := e.pool.QueryRow(context.Background(),
		`SELECT payload FROM jobs WHERE kind = 'payments.provision_account' AND payload->>'userId' = $1`, a.UserID.String()).Scan(&payload); err != nil {
		t.Fatalf("provision job: %v", err)
	}
	var job paymentsapp.ProvisionAccountJob
	if err := json.Unmarshal(payload, &job); err != nil || job.UserID != a.UserID.String() ||
		job.Name != "John Musa" || job.Email != a.Email || job.IDType != "nin" {
		t.Fatalf("payload = %s", payload)
	}
	// Monnify needs the full NIN, but it must never sit in the jobs table in
	// plain text: it travels sealed, and only the ID key opens it.
	if strings.Contains(string(payload), nin) {
		t.Fatal("provision payload contains the plain ID number")
	}
	if got, err := sealed.Open(e.svc.IDKey, job.IDSealed); err != nil || got != nin {
		t.Fatalf("sealed ID opens to %q, %v", got, err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'payments.provision_account' AND payload->>'userId' = $1`, a.UserID.String()); n != 1 {
		t.Fatalf("provision jobs = %d, want exactly 1", n)
	}
	if e.audits(t, a, "kyc.selfie_passed") != 1 || e.audits(t, a, "kyc.approved") != 1 {
		t.Fatal("missing selfie_passed/approved audit")
	}
	if n := e.count(t, `SELECT count(*) FROM kyc_checks WHERE user_id = $1 AND kind = 'selfie' AND scores ? 'livenessProbability' AND scores ? 'matchConfidence'`, a.UserID); n != 1 {
		t.Fatalf("selfie check with scores = %d", n)
	}
}

func TestSelfieNotLive(t *testing.T) {
	e := newEnv(t)
	a := e.identified(t)
	e.selfie.result = app.SelfieResult{Live: true, LivenessProbability: 40, FaceMatch: true, MatchConfidence: 99}
	v, err := e.svc.SubmitSelfie(context.Background(), a, "nin", nin, jpeg, meta)
	if err != nil || v.Status != "action_required" || v.LastFailure != "not_live" || v.NextStep != "selfie" {
		t.Fatalf("view = %+v, %v", v, err)
	}
}

// Dojah may say match=true at a confidence below our own bar.
func TestSelfieFaceMismatch(t *testing.T) {
	e := newEnv(t)
	a := e.identified(t)
	e.selfie.result = app.SelfieResult{Live: true, LivenessProbability: 98, FaceMatch: true, MatchConfidence: 70}
	v, _ := e.svc.SubmitSelfie(context.Background(), a, "nin", nin, jpeg, meta)
	if v.LastFailure != "face_mismatch" {
		t.Fatalf("view = %+v", v)
	}
}

func TestSelfieThreeFailuresRejected(t *testing.T) {
	e := newEnv(t)
	a := e.identified(t)
	e.selfie.result = app.SelfieResult{Live: false}
	var v app.View
	for i := 0; i < 3; i++ {
		v, _ = e.svc.SubmitSelfie(context.Background(), a, "nin", nin, jpeg, meta)
	}
	if v.Status != "rejected" || e.audits(t, a, "kyc.rejected") != 1 {
		t.Fatalf("view = %+v", v)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'payments.provision_account' AND payload->>'userId' = $1`, a.UserID.String()); n != 0 {
		t.Fatalf("provision jobs for rejected user = %d", n)
	}
}

func TestSelfieBeforeIdentityRefused(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	if _, err := e.svc.SubmitSelfie(context.Background(), a, "nin", nin, jpeg, meta); !errors.Is(err, domain.ErrWrongStep) {
		t.Fatalf("err = %v, want ErrWrongStep", err)
	}
	if e.selfie.calls != 0 {
		t.Fatal("provider called before identity passed")
	}
}

func TestSelfieDifferentIDRefused(t *testing.T) {
	e := newEnv(t)
	a := e.identified(t) // NIN ending 6789
	_, err := e.svc.SubmitSelfie(context.Background(), a, "nin", "70123451234", jpeg, meta)
	fieldErr(t, err, "number")
	_, err = e.svc.SubmitSelfie(context.Background(), a, "bvn", nin, jpeg, meta)
	fieldErr(t, err, "number")
	if e.selfie.calls != 0 {
		t.Fatalf("provider called %d times for a different ID", e.selfie.calls)
	}
}

func TestSelfieProviderErrorNotCounted(t *testing.T) {
	e := newEnv(t)
	a := e.identified(t)
	e.selfie.err = app.ErrProviderUnavailable
	if _, err := e.svc.SubmitSelfie(context.Background(), a, "nin", nin, jpeg, meta); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("err = %v", err)
	}
	v, _ := e.svc.Status(context.Background(), a.UserID)
	if v.Status != "in_progress" || v.AttemptsLeft != 3 {
		t.Fatalf("view = %+v", v)
	}
}

func TestEligibility(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	fresh := e.applicant(t)
	d, err := e.svc.CheckEligibility(ctx, fresh.UserID, app.ActionRunSplit)
	if err != nil || d.Allowed || d.NextStep != "profile" || d.Reason == "" {
		t.Fatalf("not started: %+v, %v", d, err)
	}

	failing := e.profiled(t)
	e.idv.result = app.IdentityResult{Found: true}
	_, _ = e.svc.SubmitIdentity(ctx, failing, "nin", nin, dob, meta)
	if d, _ := e.svc.CheckEligibility(ctx, failing.UserID, app.ActionTransferOut); d.Allowed || d.NextStep != "identity" {
		t.Fatalf("action required: %+v", d)
	}

	e.idv.result = allMatch
	ok := e.identified(t)
	_, _ = e.svc.SubmitSelfie(ctx, ok, "nin", nin, jpeg, meta)
	for _, a := range []app.Action{app.ActionActivateRule, app.ActionRunSplit, app.ActionTransferOut, app.ActionWalletToSalary, app.ActionReceiveSalary} {
		if d, err := e.svc.CheckEligibility(ctx, ok.UserID, a); err != nil || !d.Allowed {
			t.Errorf("approved %s: %+v, %v", a, d, err)
		}
	}
}

// kyc and payments stay decoupled (kyc/app doesn't import payments), so
// this pins the job kind the two sides must agree on.
func TestProvisionKindMatchesPayments(t *testing.T) {
	if app.KindProvisionAccount != paymentsapp.KindProvisionAccount {
		t.Fatalf("kyc enqueues %q, payments handles %q", app.KindProvisionAccount, paymentsapp.KindProvisionAccount)
	}
}

// FR-24: the verification result is a required notice, with no ID number
// in it, and a failed attempt tells the customer what's next.
func TestKycApprovalNotifies(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	// A failed selfie: told what's next.
	b := e.identified(t)
	e.selfie.result = app.SelfieResult{Live: true, LivenessProbability: 40, FaceMatch: true, MatchConfidence: 99}
	if _, err := e.svc.SubmitSelfie(ctx, b, "nin", nin, jpeg, meta); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.notify' AND payload->>'userId' = $1
		AND payload->>'title' = 'We need a bit more from you'`, b.UserID.String()); n != 1 {
		t.Fatalf("action required notices = %d", n)
	}

	// Approved (a fresh env: each env has its own ID key, so the same test
	// NIN isn't "already linked" to the customer above).
	e = newEnv(t)
	a := e.identified(t)
	if _, err := e.svc.SubmitSelfie(ctx, a, "nin", nin, jpeg, meta); err != nil {
		t.Fatal(err)
	}
	var payload string
	if err := e.pool.QueryRow(ctx, `SELECT payload::text FROM jobs WHERE kind = 'notifications.notify' AND payload->>'userId' = $1
		AND payload->>'event' = 'verification_result'`, a.UserID.String()).Scan(&payload); err != nil {
		t.Fatalf("notice: %v", err)
	}
	var job struct {
		Key, Title, Body string
		Email            struct{ To, Template string }
	}
	if err := json.Unmarshal([]byte(payload), &job); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(job.Key, "verification_result:"+a.UserID.String()+":approved:") || job.Title != "You're verified" ||
		job.Email.To != a.Email || job.Email.Template != "verification_result" {
		t.Fatalf("notice = %s", payload)
	}
	if strings.Contains(payload, nin) || strings.Contains(payload, nin[len(nin)-4:]) {
		t.Fatal("the notice carries the ID number")
	}
	if n := e.count(t, `SELECT count(*) FROM jobs WHERE kind = 'notifications.notify' AND payload->>'userId' = $1`, a.UserID.String()); n != 1 {
		t.Fatalf("notices = %d; the identity step alone doesn't notify", n)
	}
}
