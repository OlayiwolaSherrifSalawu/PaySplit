package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

// signedIn registers, verifies and signs in a customer.
func (e *env) signedIn(t *testing.T, email string) (domain.User, app.Session) {
	t.Helper()
	ctx := context.Background()
	if err := e.svc.VerifyEmail(ctx, e.registerAndGetVerifyToken(t, email), meta); err != nil {
		t.Fatal(err)
	}
	return e.login(t, email, "Salary2026")
}

func (e *env) login(t *testing.T, email, password string) (domain.User, app.Session) {
	t.Helper()
	_, s, u, err := e.svc.Login(context.Background(), email, password, domain.RoleCustomer, meta)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return u, s
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// FR-25, FR-33: names can change; only an admin keeps a phone here (a
// customer's phone belongs to verification); every change is audited.
func TestUpdateProfile(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u, _ := e.signedIn(t, dbtest.UniqueEmail(t))

	got, err := e.svc.UpdateProfile(ctx, u, "  Adaeze ", "Obi-Okafor", "", meta)
	if err != nil || got.FirstName != "Adaeze" || got.LastName != "Obi-Okafor" {
		t.Fatalf("update = %+v, %v", got, err)
	}
	if again, _ := e.store.UserByID(ctx, u.ID); again.FirstName != "Adaeze" {
		t.Fatalf("not saved: %+v", again)
	}
	var ve app.ValidationError
	if _, err := e.svc.UpdateProfile(ctx, u, "Ada", "Obi", "+2348012345678", meta); !errors.As(err, &ve) ||
		ve.Fields["phone"] != "Your phone number is managed in verification" {
		t.Fatalf("customer phone: %v", err)
	}
	if _, err := e.svc.UpdateProfile(ctx, u, "", "Obi", "", meta); !errors.As(err, &ve) || ve.Fields["firstName"] == "" {
		t.Fatalf("empty name: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE action = 'profile_updated' AND target_id = $1 AND actor_user_id = $2`, u.ID.String(), u.ID); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}

	admin, err := e.svc.CreateAdmin(ctx, "Ops", "Lead", dbtest.UniqueEmail(t), "Salary2026")
	if err != nil {
		t.Fatal(err)
	}
	got, err = e.svc.UpdateProfile(ctx, admin, "Ops", "Lead", "+2348012345678", meta)
	if err != nil || got.Phone != "+2348012345678" {
		t.Fatalf("admin phone = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateProfile(ctx, admin, "Ops", "Lead", "0801-234", meta); !errors.As(err, &ve) || ve.Fields["phone"] == "" {
		t.Fatalf("bad phone: %v", err)
	}
}

// FR-25: changing the password needs the current one, signs out every
// other session, emails the owner, and is rate limited.
func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	u, current := e.signedIn(t, email)
	_, other := e.login(t, email, "Salary2026")

	if err := e.svc.ChangePassword(ctx, u, current.ID, "NotMyPass1", "Payday2027", "Payday2027", meta); !errors.Is(err, app.ErrWrongPassword) {
		t.Fatalf("wrong current: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE user_id = $1`, u.ID); n != 2 {
		t.Fatalf("a refused change touched sessions: %d", n)
	}
	var ve app.ValidationError
	if err := e.svc.ChangePassword(ctx, u, current.ID, "Salary2026", "short", "other", meta); !errors.As(err, &ve) ||
		ve.Fields["newPassword"] == "" || ve.Fields["confirmPassword"] == "" {
		t.Fatalf("weak new password: %v", err)
	}
	if err := e.svc.ChangePassword(ctx, u, current.ID, "Salary2026", "Payday2027", "Payday2027", meta); err != nil {
		t.Fatalf("change: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE user_id = $1 AND id = $2`, u.ID, current.ID); n != 1 {
		t.Fatal("the current session was signed out")
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE id = $1`, other.ID); n != 0 {
		t.Fatal("the other session survived")
	}
	if _, _, _, err := e.svc.Login(ctx, email, "Salary2026", domain.RoleCustomer, meta); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("old password still works: %v", err)
	}
	e.login(t, email, "Payday2027")
	jobs := e.emailJobs(t, email)
	if jobs[len(jobs)-1].Template != "password_changed" {
		t.Fatalf("last email = %+v", jobs[len(jobs)-1])
	}
	if n := e.count(t, `SELECT count(*) FROM audit_events WHERE action = 'password_changed' AND target_id = $1`, u.ID.String()); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}

	// Every attempt counts: wrong, weak and the success make three; two
	// more wrong make five; the sixth inside 15 minutes is refused.
	for range 2 {
		if err := e.svc.ChangePassword(ctx, u, current.ID, "NotMyPass1", "Payday2028", "Payday2028", meta); !errors.Is(err, app.ErrWrongPassword) {
			t.Fatalf("attempt: %v", err)
		}
	}
	var rl app.RateLimitedError
	if err := e.svc.ChangePassword(ctx, u, current.ID, "Payday2027", "Payday2028", "Payday2028", meta); !errors.As(err, &rl) {
		t.Fatalf("6th attempt: %v", err)
	}
	e.clock.Advance(16 * time.Minute)
	if err := e.svc.ChangePassword(ctx, u, current.ID, "Payday2027", "Payday2028", "Payday2028", meta); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

// FR-25: a session that outlives its account's closure is refused, and an
// admin can't close their account here.
func TestClosedAccountSessionRefused(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	if err := e.svc.VerifyEmail(ctx, e.registerAndGetVerifyToken(t, email), meta); err != nil {
		t.Fatal(err)
	}
	token, _, u, err := e.svc.Login(ctx, email, "Salary2026", domain.RoleCustomer, meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE users SET closed_at = now() WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Authenticate(ctx, token); !errors.Is(err, app.ErrUnauthenticated) {
		t.Fatalf("closed user's session: %v", err)
	}
	if closed, err := e.svc.IsClosed(ctx, u.ID); err != nil || !closed {
		t.Fatalf("IsClosed = %v, %v", closed, err)
	}
	admin, err := e.svc.CreateAdmin(ctx, "Ops", "Lead", dbtest.UniqueEmail(t), "Salary2026")
	if err != nil {
		t.Fatal(err)
	}
	e.svc.Closure = func(context.Context, uuid.UUID) (string, error) { return "", nil }
	if err := e.svc.CloseAccount(ctx, admin, "Salary2026", meta); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("admin closing: %v", err)
	}
}
