// Integration tests for the KYC use cases: the real app.Service and Postgres
// store, programmable stub providers, and a clock the test controls.
package kyc_test

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

type stubIdentity struct {
	onCall   func() // runs during the provider call (e.g. to cancel the request)
	mu       sync.Mutex
	result   app.IdentityResult
	err      error
	delay    time.Duration
	calls    int
	deadline time.Time // the context deadline of the last call (zero = none)
}

func (s *stubIdentity) VerifyIdentity(ctx context.Context, _ domain.IDType, _, _, _ string, _ time.Time) (app.IdentityResult, error) {
	time.Sleep(s.delay)
	if s.onCall != nil {
		s.onCall()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	s.deadline, _ = ctx.Deadline()
	return s.result, s.err
}

type stubSelfie struct {
	mu       sync.Mutex
	result   app.SelfieResult
	err      error
	calls    int
	deadline time.Time
}

func (s *stubSelfie) CheckSelfie(ctx context.Context, _ domain.IDType, _ string, _ []byte) (app.SelfieResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	s.deadline, _ = ctx.Deadline()
	return s.result, s.err
}

var (
	allMatch   = app.IdentityResult{Found: true, FirstNameMatch: true, LastNameMatch: true, DOBMatch: true}
	goodSelfie = app.SelfieResult{Live: true, LivenessProbability: 98, FaceMatch: true, MatchConfidence: 99.9}
	meta       = app.RequestMeta{IP: "203.0.113.7", UserAgent: "go-test"}
)

const (
	nin = "70123456789"
	dob = "1982-01-01"
)

type env struct {
	svc    *app.Service
	pool   *pgxpool.Pool
	idv    *stubIdentity
	selfie *stubSelfie
	now    time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	e := &env{pool: pool, idv: &stubIdentity{result: allMatch}, selfie: &stubSelfie{result: goodSelfie},
		now: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	e.svc = app.NewService(postgres.NewStore(pool), e.idv, e.selfie, testIDKey(), func() time.Time { return e.now })
	return e
}

// testIDKey is a fresh fingerprint key per test. Every test uses the same
// demo NIN in one shared database, and "one ID, one account" is enforced by
// a unique fingerprint; a per-test key gives each test its own fingerprints.
func testIDKey() []byte {
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	return k
}

// applicant inserts a real (verified) customer row and returns it.
func (e *env) applicant(t *testing.T) app.Applicant {
	t.Helper()
	var id uuid.UUID
	email := dbtest.UniqueEmail(t)
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, email_verified_at) VALUES ('John','Musa',$1,'x',now()) RETURNING id`,
		email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return app.Applicant{UserID: id, FirstName: "John", LastName: "Musa", Email: email}
}

func (e *env) profiled(t *testing.T) app.Applicant {
	t.Helper()
	a := e.applicant(t)
	if _, err := e.svc.SaveProfile(context.Background(), a, "NG", "08031234567", meta); err != nil {
		t.Fatal(err)
	}
	return a
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) audits(t *testing.T, a app.Applicant, action string) int {
	return e.count(t, `SELECT count(*) FROM audit_events WHERE action = $1 AND target_id = $2`, action, a.UserID.String())
}

func fieldErr(t *testing.T, err error, field string) {
	t.Helper()
	var ve app.ValidationError
	if !errors.As(err, &ve) || ve.Fields[field] == "" {
		t.Fatalf("err = %v, want ValidationError on %q", err, field)
	}
}

func TestStatusNotStarted(t *testing.T) {
	e := newEnv(t)
	v, err := e.svc.Status(context.Background(), e.applicant(t).UserID)
	if err != nil || v.Status != "not_started" || v.NextStep != "profile" {
		t.Fatalf("view = %+v, %v", v, err)
	}
}

func TestSaveProfileNormalizesPhoneAndAudits(t *testing.T) {
	e := newEnv(t)
	a := e.applicant(t)
	v, err := e.svc.SaveProfile(context.Background(), a, "NG", "0803 123 4567", meta)
	if err != nil || v.Status != "in_progress" || v.NextStep != "identity" || v.PhoneMasked != "+234******4567" || v.Country != "NG" {
		t.Fatalf("view = %+v, %v", v, err)
	}
	if n := e.count(t, `SELECT count(*) FROM kyc_cases WHERE user_id = $1 AND phone = '+2348031234567'`, a.UserID); n != 1 {
		t.Fatalf("stored phone rows = %d", n)
	}
	if e.audits(t, a, "kyc.profile_saved") != 1 {
		t.Fatal("no kyc.profile_saved audit")
	}
}

func TestSaveProfileValidation(t *testing.T) {
	e := newEnv(t)
	a := e.applicant(t)
	_, err := e.svc.SaveProfile(context.Background(), a, "NG", "012345678", meta)
	fieldErr(t, err, "phone")
	_, err = e.svc.SaveProfile(context.Background(), a, "GH", "0241234567", meta)
	fieldErr(t, err, "country")
}

func TestIdentityPassesNIN(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	v, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta)
	if err != nil || v.Status != "in_progress" || v.NextStep != "selfie" || v.IDMasked != "*******6789" || v.IDType != "nin" {
		t.Fatalf("view = %+v, %v", v, err)
	}
	if n := e.count(t, `SELECT count(*) FROM kyc_checks WHERE user_id = $1 AND kind = 'identity' AND outcome = 'passed'`, a.UserID); n != 1 {
		t.Fatalf("passed checks = %d", n)
	}
	if e.audits(t, a, "kyc.identity_passed") != 1 {
		t.Fatal("no kyc.identity_passed audit")
	}
}

func TestIdentityNameMismatch(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	e.idv.result = app.IdentityResult{Found: true, FirstNameMatch: true, LastNameMatch: false, DOBMatch: true}
	v, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta)
	if err != nil || v.Status != "action_required" || v.LastFailure != "name_mismatch" || v.AttemptsLeft != 2 {
		t.Fatalf("view = %+v, %v", v, err)
	}
	if e.audits(t, a, "kyc.identity_failed") != 1 {
		t.Fatal("no kyc.identity_failed audit")
	}
}

func TestIdentityDOBMismatchThenRetryPasses(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	e.idv.result = app.IdentityResult{Found: true, FirstNameMatch: true, LastNameMatch: true, DOBMatch: false}
	v, _ := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, "1990-01-01", meta)
	if v.LastFailure != "dob_mismatch" {
		t.Fatalf("view = %+v", v)
	}
	e.idv.result = allMatch
	v, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta)
	if err != nil || v.NextStep != "selfie" || v.LastFailure != "" {
		t.Fatalf("view = %+v, %v", v, err)
	}
}

func TestIdentityThreeFailuresRejected(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	e.idv.result = app.IdentityResult{Found: true, FirstNameMatch: false, LastNameMatch: true, DOBMatch: true}
	var v app.View
	for i := 0; i < 3; i++ {
		v, _ = e.svc.SubmitIdentity(context.Background(), a, "bvn", "22222222222", dob, meta)
	}
	if v.Status != "rejected" || v.NextStep != "support" {
		t.Fatalf("view = %+v", v)
	}
	if e.audits(t, a, "kyc.rejected") != 1 {
		t.Fatal("no kyc.rejected audit")
	}
	if _, err := e.svc.SubmitIdentity(context.Background(), a, "bvn", "22222222222", dob, meta); !errors.Is(err, domain.ErrCaseClosed) {
		t.Fatalf("4th submit err = %v, want ErrCaseClosed", err)
	}
}

func TestIdentityNotFoundCountsAttempt(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	e.idv.result = app.IdentityResult{}
	v, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta)
	if err != nil || v.LastFailure != "not_found" || v.AttemptsLeft != 2 {
		t.Fatalf("view = %+v, %v", v, err)
	}
}

func TestIdentityProviderErrorNotCounted(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	e.idv.err = app.ErrProviderUnavailable
	if _, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("err = %v", err)
	}
	v, _ := e.svc.Status(context.Background(), a.UserID)
	if v.Status != "in_progress" || v.AttemptsLeft != 3 {
		t.Fatalf("view after provider error = %+v", v)
	}
	if n := e.count(t, `SELECT count(*) FROM kyc_checks WHERE user_id = $1 AND outcome = 'error'`, a.UserID); n != 1 {
		t.Fatalf("error checks = %d, want 1", n)
	}
}

func TestIdentityBeforeProfileRefused(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.SubmitIdentity(context.Background(), e.applicant(t), "nin", nin, dob, meta); !errors.Is(err, domain.ErrWrongStep) {
		t.Fatalf("err = %v, want ErrWrongStep", err)
	}
}

func TestIdentityInputValidation(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	for _, tc := range []struct{ idType, number, dob, field string }{
		{"nin", nin, "2026-02-30", "dob"},
		{"nin", nin, "tomorrow", "dob"},
		{"nin", nin, "2026-12-09", "dob"}, // after today (fake clock)
		{"nin", "123", dob, "number"},
		{"passport", nin, dob, "idType"},
	} {
		_, err := e.svc.SubmitIdentity(context.Background(), a, tc.idType, tc.number, tc.dob, meta)
		fieldErr(t, err, tc.field)
	}
	if e.idv.calls != 0 {
		t.Fatalf("provider called %d times for invalid input", e.idv.calls)
	}
}

// A second submission while the first is still with the provider is refused
// at once (FOR UPDATE NOWAIT) instead of queueing on the row lock. Queued
// requests would each hold a pooled DB connection for the whole provider
// call, so one user double-tapping during a Dojah slowdown could starve the
// pool and hang every request. Only one attempt is used.
func TestIdentityParallelSubmitRefusedWhileBusy(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	e.idv.result = app.IdentityResult{Found: true, FirstNameMatch: false, LastNameMatch: true, DOBMatch: true}
	e.idv.delay = 300 * time.Millisecond
	first := make(chan error, 1)
	go func() { _, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta); first <- err }()
	time.Sleep(100 * time.Millisecond) // the first now holds the lock and is "calling Dojah"
	_, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta)
	if !errors.Is(err, app.ErrVerificationInProgress) {
		t.Fatalf("second submit err = %v, want ErrVerificationInProgress", err)
	}
	if err := <-first; err != nil {
		t.Fatalf("first submit: %v", err)
	}
	if n := e.count(t, `SELECT identity_attempts FROM kyc_cases WHERE user_id = $1`, a.UserID); n != 1 {
		t.Fatalf("identity_attempts = %d, want 1", n)
	}
	if e.idv.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", e.idv.calls)
	}
}

// Every provider call runs under one overall deadline, so the row lock (and
// the HTTP request) can't outlive it, even though the selfie makes two calls.
func TestProviderCallsHaveDeadline(t *testing.T) {
	e := newEnv(t)
	a := e.profiled(t)
	start := time.Now()
	if _, err := e.svc.SubmitIdentity(context.Background(), a, "nin", nin, dob, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SubmitSelfie(context.Background(), a, "nin", nin, []byte{0xFF, 0xD8, 0xFF}, meta); err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string]time.Time{"identity": e.idv.deadline, "selfie": e.selfie.deadline} {
		if d.IsZero() || d.After(start.Add(app.ProviderTimeout+time.Second)) {
			t.Errorf("%s deadline = %v, want within %v", name, d, app.ProviderTimeout)
		}
	}
	if app.ProviderTimeout > 20*time.Second {
		t.Errorf("ProviderTimeout = %v; must stay under the server's 30s WriteTimeout", app.ProviderTimeout)
	}
}
