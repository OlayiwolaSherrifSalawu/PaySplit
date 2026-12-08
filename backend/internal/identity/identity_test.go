// Integration tests for the identity use cases: the real app.Service wired to
// the real Postgres store and Argon2 hasher (cheap settings), with a clock the
// test controls. Emails are checked by reading the jobs the service enqueued.
package identity_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

const baseURL = "https://app.test"

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type env struct {
	svc   *app.Service
	store *postgres.Store
	pool  *pgxpool.Pool
	clock *clock
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	store := postgres.NewStore(pool)
	clk := &clock{t: time.Now().UTC().Truncate(time.Second)}
	cheap := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1} // fast tests; production uses Default()
	svc, err := app.NewService(store, cheap, clk.Now, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	// Each test gets its own client IP: per-IP limits count events in the
	// shared test database, so a fixed IP would let earlier tests (and
	// earlier runs) push later ones over the limit.
	meta = app.RequestMeta{IP: uniqueIP(), UserAgent: "go-test"}
	return &env{svc: svc, store: store, pool: pool, clock: clk}
}

// meta is the current test's request metadata (reset by newEnv; tests
// don't run in parallel).
var meta app.RequestMeta

// uniqueIP returns a random address in 198.18.0.0/15 (reserved for testing).
func uniqueIP() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return fmt.Sprintf("198.%d.%d.%d", 18+b[0]%2, b[1], b[2])
}

func validInput(email string) app.RegisterInput {
	return app.RegisterInput{FirstName: "Ada", LastName: "Obi", Email: email, Password: "Salary2026", ConfirmPassword: "Salary2026"}
}

// emailJobs returns the email jobs queued for an address, oldest first.
func (e *env) emailJobs(t *testing.T, to string) []app.EmailJob {
	t.Helper()
	rows, err := e.pool.Query(context.Background(),
		`SELECT payload FROM jobs WHERE kind = 'email.send' AND payload->>'to' = $1 ORDER BY id`, to)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []app.EmailJob
	for rows.Next() {
		var raw []byte
		var j app.EmailJob
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			t.Fatal(err)
		}
		out = append(out, j)
	}
	return out
}

func tokenFrom(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	tok := u.Query().Get("token")
	if tok == "" {
		t.Fatalf("no token in link %q", link)
	}
	return tok
}

func (e *env) userCount(t *testing.T, email string) int {
	t.Helper()
	var n int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM users WHERE email = $1`, email).Scan(&n)
	return n
}

func (e *env) registerAndGetVerifyToken(t *testing.T, email string) string {
	t.Helper()
	if err := e.svc.Register(context.Background(), validInput(email), meta); err != nil {
		t.Fatalf("Register: %v", err)
	}
	jobs := e.emailJobs(t, email)
	return tokenFrom(t, jobs[len(jobs)-1].Data["link"])
}

func TestRegisterNewUserQueuesVerifyEmail(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)

	if err := e.svc.Register(ctx, validInput(email), meta); err != nil {
		t.Fatal(err)
	}
	jobs := e.emailJobs(t, email)
	if len(jobs) != 1 || jobs[0].Template != "verify_email" {
		t.Fatalf("jobs = %+v, want one verify_email", jobs)
	}
	if !strings.HasPrefix(jobs[0].Data["link"], baseURL+"/verify-email?token=") || jobs[0].Data["firstName"] != "Ada" {
		t.Fatalf("data = %v", jobs[0].Data)
	}
	u, _, err := e.store.UserByEmail(ctx, email)
	if err != nil || u.EmailVerified() || u.Role != domain.RoleCustomer {
		t.Fatalf("user = %+v, %v; want unverified customer", u, err)
	}
	var n int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE action = 'user.registered' AND target_id = $1 AND ip = $2`,
		u.ID.String(), meta.IP).Scan(&n)
	if n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
}

func TestRegisterValidationCollectsAllFields(t *testing.T) {
	e := newEnv(t)
	err := e.svc.Register(context.Background(), app.RegisterInput{}, meta)
	var ve app.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
	for _, f := range []string{"firstName", "lastName", "email", "password", "confirmPassword"} {
		if ve.Fields[f] == "" {
			t.Errorf("missing field error for %s (got %v)", f, ve.Fields)
		}
	}

	in := validInput(dbtest.UniqueEmail(t))
	in.ConfirmPassword = "Different2026"
	err = e.svc.Register(context.Background(), in, meta)
	if !errors.As(err, &ve) || ve.Fields["confirmPassword"] != "Passwords do not match" || len(ve.Fields) != 1 {
		t.Fatalf("mismatch err = %v (%v)", err, ve.Fields)
	}
}

func TestRegisterDuplicateDifferentCase(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)

	if err := e.svc.Register(ctx, validInput(email), meta); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(61 * time.Second) // past the 1-per-minute limit
	if err := e.svc.Register(ctx, validInput("  "+strings.ToUpper(email)+" "), meta); err != nil {
		t.Fatalf("duplicate register err = %v, want nil (no enumeration)", err)
	}
	if n := e.userCount(t, email); n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}
	jobs := e.emailJobs(t, email)
	if len(jobs) != 2 || jobs[1].Template != "already_registered" ||
		jobs[1].Data["loginLink"] != baseURL+"/login" || jobs[1].Data["resetLink"] != baseURL+"/forgot-password" {
		t.Fatalf("jobs = %+v, want verify_email then already_registered", jobs)
	}
}

func TestRegisterConcurrentSameEmail(t *testing.T) {
	e := newEnv(t)
	email := dbtest.UniqueEmail(t)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = e.svc.Register(context.Background(), validInput(email), meta)
		}()
	}
	wg.Wait()
	// The guarantee: never a database error and never two accounts. The
	// rate limit may turn the second attempt into a 429, which is fine.
	okCount := 0
	for _, err := range errs {
		var rl app.RateLimitedError
		switch {
		case err == nil:
			okCount++
		case errors.As(err, &rl):
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if okCount == 0 || e.userCount(t, email) != 1 {
		t.Fatalf("ok = %d, users = %d; want >=1 ok and exactly 1 user", okCount, e.userCount(t, email))
	}
}

func TestVerifyEmailSuccess(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	tok := e.registerAndGetVerifyToken(t, email)

	if err := e.svc.VerifyEmail(ctx, tok, meta); err != nil {
		t.Fatal(err)
	}
	u, _, _ := e.store.UserByEmail(ctx, email)
	if !u.EmailVerified() {
		t.Fatal("user not verified")
	}
}

func TestVerifyEmailTokenReuse(t *testing.T) {
	e := newEnv(t)
	tok := e.registerAndGetVerifyToken(t, dbtest.UniqueEmail(t))
	if err := e.svc.VerifyEmail(context.Background(), tok, meta); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.VerifyEmail(context.Background(), tok, meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("second use err = %v, want ErrInvalidOrExpiredToken", err)
	}
}

func TestVerifyEmailExpired(t *testing.T) {
	e := newEnv(t)
	tok := e.registerAndGetVerifyToken(t, dbtest.UniqueEmail(t))
	e.clock.Advance(24*time.Hour + time.Second)
	if err := e.svc.VerifyEmail(context.Background(), tok, meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("err = %v, want ErrInvalidOrExpiredToken", err)
	}
}

func TestVerifyEmailUnknownToken(t *testing.T) {
	e := newEnv(t)
	if err := e.svc.VerifyEmail(context.Background(), "not-a-real-token", meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("err = %v, want ErrInvalidOrExpiredToken", err)
	}
}

func TestTokenPurposeIsolation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	_ = e.svc.Register(ctx, validInput(email), meta)
	u, _, _ := e.store.UserByEmail(ctx, email)

	raw, hash, _ := domain.NewToken()
	if err := e.store.CreateEmailToken(ctx, u.ID, domain.PurposeResetPassword, hash, e.clock.Now(), e.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.VerifyEmail(ctx, raw, meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("reset token accepted by VerifyEmail: err = %v", err)
	}
}

func TestResendRateLimited(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	_ = e.svc.Register(ctx, validInput(email), meta)

	if err := e.svc.ResendVerification(ctx, email, meta); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(10 * time.Second)
	var rl app.RateLimitedError
	if err := e.svc.ResendVerification(ctx, email, meta); !errors.As(err, &rl) || rl.RetryAfter != 50*time.Second {
		t.Fatalf("err = %v (retry %v), want RateLimitedError with 50s", err, rl.RetryAfter)
	}

	// Four more, a minute apart, are allowed (5 in the hour); the 6th is not.
	for i := 0; i < 4; i++ {
		e.clock.Advance(61 * time.Second)
		if err := e.svc.ResendVerification(ctx, email, meta); err != nil {
			t.Fatalf("resend %d: %v", i+2, err)
		}
	}
	e.clock.Advance(61 * time.Second)
	if err := e.svc.ResendVerification(ctx, email, meta); !errors.As(err, &rl) {
		t.Fatalf("6th resend in an hour err = %v, want RateLimitedError", err)
	}
	if got := len(e.emailJobs(t, email)); got != 6 { // 1 from register + 5 resends
		t.Fatalf("email jobs = %d, want 6", got)
	}
}

func TestResendUnknownEmailIsSilent(t *testing.T) {
	e := newEnv(t)
	email := dbtest.UniqueEmail(t)
	if err := e.svc.ResendVerification(context.Background(), email, meta); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if n := len(e.emailJobs(t, email)); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
}

func TestResendForVerifiedUserSendsNothing(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	tok := e.registerAndGetVerifyToken(t, email)
	_ = e.svc.VerifyEmail(ctx, tok, meta)
	if err := e.svc.ResendVerification(ctx, email, meta); err != nil {
		t.Fatal(err)
	}
	verifies := 0
	for _, j := range e.emailJobs(t, email) {
		if j.Template == "verify_email" {
			verifies++
		}
	}
	if verifies != 1 {
		t.Fatalf("verification emails = %d, want 1 (no resend to a verified user)", verifies)
	}
}

// FR-24: one welcome email, after the email is verified, however many
// verification links the customer clicks.
func TestWelcomeAfterVerify(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	first := e.registerAndGetVerifyToken(t, email)
	// A second link (resend from another network), still unused.
	if err := e.svc.ResendVerification(ctx, email, app.RequestMeta{IP: uniqueIP()}); err != nil {
		t.Fatal(err)
	}
	jobs := e.emailJobs(t, email)
	second := tokenFrom(t, jobs[len(jobs)-1].Data["link"])
	welcomes := func() int {
		n := 0
		for _, j := range e.emailJobs(t, email) {
			if j.Template == "welcome" {
				n++
				if j.Data["firstName"] != "Ada" {
					t.Fatalf("welcome data = %v", j.Data)
				}
			}
		}
		return n
	}
	if welcomes() != 0 {
		t.Fatal("welcome before verifying")
	}
	if err := e.svc.VerifyEmail(ctx, first, meta); err != nil {
		t.Fatal(err)
	}
	if n := welcomes(); n != 1 {
		t.Fatalf("welcomes = %d", n)
	}
	if err := e.svc.VerifyEmail(ctx, first, meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("second use of a link: %v", err)
	}
	_ = e.svc.VerifyEmail(ctx, second, meta) // already verified: no second welcome either way
	if n := welcomes(); n != 1 {
		t.Fatalf("welcomes = %d after more clicks", n)
	}
}
