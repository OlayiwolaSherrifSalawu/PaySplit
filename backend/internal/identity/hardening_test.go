package identity_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

// Tests added after the M1 branch review (the "deferred minors").

var attacker = app.RequestMeta{IP: "198.51.100.66", UserAgent: "spam"}

// Someone spamming sign-up with another person's email, from their own IP,
// must not lock the real owner out: the per-person limit is keyed on email + IP.
func TestRegisterSpamFromAnotherIPDoesNotBlockOwner(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)

	for i := 0; i < 5; i++ {
		if err := e.svc.Register(ctx, validInput(email), attacker); err != nil {
			t.Fatalf("attacker attempt %d: %v", i+1, err)
		}
		e.clock.Advance(61 * time.Second)
	}
	var rl app.RateLimitedError
	if err := e.svc.Register(ctx, validInput(email), attacker); !errors.As(err, &rl) {
		t.Fatalf("attacker 6th attempt = %v, want RateLimitedError", err)
	}
	if err := e.svc.Register(ctx, validInput(email), meta); err != nil {
		t.Fatalf("owner = %v, want nil", err)
	}
}

// Many IPs hammering one address can't bomb its inbox: past 10 emails in an
// hour, requests still succeed (no lockout signal) but nothing more is sent.
func TestRegisterInboxCapSilentlyStopsEmails(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)

	for i := 0; i < 15; i++ {
		m := app.RequestMeta{IP: fmt.Sprintf("198.51.100.%d", i+1)}
		if err := e.svc.Register(ctx, validInput(email), m); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if got := len(e.emailJobs(t, email)); got != 10 {
		t.Fatalf("email jobs = %d, want 10 (inbox cap)", got)
	}
}

// Resend and forgot-password use the same two-level limit.
func TestResendAndForgotSpamFromAnotherIPDoesNotBlockOwner(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(e *env, email string, m app.RequestMeta) error
	}{
		{"resend", func(e *env, email string, m app.RequestMeta) error {
			return e.svc.ResendVerification(context.Background(), email, m)
		}},
		{"forgot", func(e *env, email string, m app.RequestMeta) error {
			return e.svc.ForgotPassword(context.Background(), email, m)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			email := dbtest.UniqueEmail(t)
			_ = e.svc.Register(context.Background(), validInput(email), meta)
			e.clock.Advance(2 * time.Minute)

			if err := tc.call(e, email, attacker); err != nil {
				t.Fatal(err)
			}
			var rl app.RateLimitedError
			if err := tc.call(e, email, attacker); !errors.As(err, &rl) {
				t.Fatalf("attacker 2nd = %v, want RateLimitedError", err)
			}
			if err := tc.call(e, email, meta); err != nil {
				t.Fatalf("owner = %v, want nil", err)
			}
		})
	}
}

// An admin who hits "register" by mistake is pointed at the admin pages.
func TestRegisterDuplicateAdminEmailGetsAdminLinks(t *testing.T) {
	e := newEnv(t)
	email := e.adminUser(t)

	if err := e.svc.Register(context.Background(), validInput(email), meta); err != nil {
		t.Fatal(err)
	}
	jobs := e.emailJobs(t, email)
	last := jobs[len(jobs)-1]
	if last.Template != "already_registered" ||
		last.Data["loginLink"] != baseURL+"/admin/login" ||
		last.Data["resetLink"] != baseURL+"/admin/forgot-password" {
		t.Fatalf("job = %+v, want already_registered with /admin links", last)
	}
}

// Every timestamp comes from the service clock, so tests (and later replays)
// see one consistent "now".
func TestEmailTokenCreatedAtUsesServiceClock(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	e.clock.Advance(240 * time.Hour) // far from the wall clock

	if err := e.svc.Register(ctx, validInput(email), meta); err != nil {
		t.Fatal(err)
	}
	var created time.Time
	if err := e.pool.QueryRow(ctx, `SELECT t.created_at FROM email_tokens t JOIN users u ON u.id = t.user_id WHERE u.email = $1`,
		email).Scan(&created); err != nil {
		t.Fatal(err)
	}
	if !created.Equal(e.clock.Now()) {
		t.Fatalf("created_at = %v, want service clock %v", created, e.clock.Now())
	}
}

// The audit log says which login page a failed attempt used.
func TestFailedLoginAuditsWhichDoor(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.adminUser(t)

	if _, _, _, err := e.svc.Login(ctx, email, "Wrong-pass1", domain.RoleAdmin, meta); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	var door string
	if err := e.pool.QueryRow(ctx, `SELECT metadata->>'door' FROM audit_events WHERE action = 'auth.login_failed' AND metadata->>'email' = $1`,
		email).Scan(&door); err != nil || door != "admin" {
		t.Fatalf("door = %q, %v; want admin", door, err)
	}
}
