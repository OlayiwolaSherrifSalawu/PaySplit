package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

const password = "Salary2026"

func (e *env) verifiedCustomer(t *testing.T) string {
	t.Helper()
	email := dbtest.UniqueEmail(t)
	tok := e.registerAndGetVerifyToken(t, email)
	if err := e.svc.VerifyEmail(context.Background(), tok, meta); err != nil {
		t.Fatal(err)
	}
	return email
}

// adminUser inserts an admin directly (the CLI that creates admins is Task 8).
func (e *env) adminUser(t *testing.T) string {
	t.Helper()
	email := dbtest.UniqueEmail(t)
	phc, _ := argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}.Hash(password)
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, role, email_verified_at)
		 VALUES ('Ade', 'Admin', $1, $2, 'admin', now())`, email, phc)
	if err != nil {
		t.Fatal(err)
	}
	return email
}

func TestLoginSuccessCreatesSession(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)

	raw, sess, user, err := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta)
	if err != nil {
		t.Fatal(err)
	}
	if raw == "" || user.Email != email || sess.ExpiresAt != e.clock.Now().Add(7*24*time.Hour) {
		t.Fatalf("raw=%q user=%+v session=%+v", raw, user, sess)
	}
	gotSess, gotUser, err := e.svc.Authenticate(ctx, raw)
	if err != nil || gotUser.ID != user.ID || gotSess.ID != sess.ID {
		t.Fatalf("Authenticate = %+v, %+v, %v", gotSess, gotUser, err)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	e := newEnv(t)
	email := e.verifiedCustomer(t)
	if _, _, _, err := e.svc.Login(context.Background(), email, "Wrong2026", domain.RoleCustomer, meta); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoginUnknownEmail(t *testing.T) {
	e := newEnv(t)
	if _, _, _, err := e.svc.Login(context.Background(), dbtest.UniqueEmail(t), password, domain.RoleCustomer, meta); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoginUnverified(t *testing.T) {
	e := newEnv(t)
	email := dbtest.UniqueEmail(t)
	_ = e.svc.Register(context.Background(), validInput(email), meta)
	if _, _, _, err := e.svc.Login(context.Background(), email, password, domain.RoleCustomer, meta); !errors.Is(err, app.ErrEmailNotVerified) {
		t.Fatalf("err = %v, want ErrEmailNotVerified", err)
	}
}

func TestLoginLockedAfterFiveFailures(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	for i := 0; i < 5; i++ {
		if _, _, _, err := e.svc.Login(ctx, email, "Wrong2026", domain.RoleCustomer, meta); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatalf("failure %d: err = %v", i+1, err)
		}
	}
	var rl app.RateLimitedError
	if _, _, _, err := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta); !errors.As(err, &rl) || rl.RetryAfter != 15*time.Minute {
		t.Fatalf("6th attempt err = %v (retry %v), want RateLimitedError 15m even with the right password", err, rl.RetryAfter)
	}
	e.clock.Advance(15 * time.Minute)
	if _, _, _, err := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta); err != nil {
		t.Fatalf("after 15m err = %v, want success", err)
	}
}

func TestAdminCannotUseCustomerLogin(t *testing.T) {
	e := newEnv(t)
	email := e.adminUser(t)
	if _, _, _, err := e.svc.Login(context.Background(), email, password, domain.RoleCustomer, meta); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestCustomerCannotUseAdminLogin(t *testing.T) {
	e := newEnv(t)
	email := e.verifiedCustomer(t)
	if _, _, _, err := e.svc.Login(context.Background(), email, password, domain.RoleAdmin, meta); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestAdminLoginShortSession(t *testing.T) {
	e := newEnv(t)
	_, sess, user, err := e.svc.Login(context.Background(), e.adminUser(t), password, domain.RoleAdmin, meta)
	if err != nil || user.Role != domain.RoleAdmin || sess.ExpiresAt != e.clock.Now().Add(12*time.Hour) {
		t.Fatalf("admin login = %+v, %+v, %v", sess, user, err)
	}
}

func (e *env) sessionCount(t *testing.T, email string) int {
	var n int
	_ = e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM sessions s JOIN users u ON u.id = s.user_id WHERE u.email = $1`, email).Scan(&n)
	return n
}

func TestAuthenticateIdleExpiry(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	raw, _, _, _ := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta)

	e.clock.Advance(24*time.Hour + time.Second)
	if _, _, err := e.svc.Authenticate(ctx, raw); !errors.Is(err, app.ErrUnauthenticated) {
		t.Fatalf("err = %v, want ErrUnauthenticated", err)
	}
	if n := e.sessionCount(t, email); n != 0 {
		t.Fatalf("expired session rows = %d, want 0 (deleted)", n)
	}
}

func TestAuthenticateActivityKeepsSessionAlive(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	raw, _, _, _ := e.svc.Login(ctx, e.verifiedCustomer(t), password, domain.RoleCustomer, meta)
	for i := 0; i < 3; i++ { // 3 x 20h of activity: past the 24h idle limit in total
		e.clock.Advance(20 * time.Hour)
		if _, _, err := e.svc.Authenticate(ctx, raw); err != nil {
			t.Fatalf("after %dh active: %v", 20*(i+1), err)
		}
	}
}

func TestAuthenticateAdminIdle30m(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	raw, _, _, _ := e.svc.Login(ctx, e.adminUser(t), password, domain.RoleAdmin, meta)
	e.clock.Advance(29 * time.Minute)
	if _, _, err := e.svc.Authenticate(ctx, raw); err != nil {
		t.Fatalf("at 29m: %v", err)
	}
	e.clock.Advance(30 * time.Minute) // idle since the touch at 29m
	if _, _, err := e.svc.Authenticate(ctx, raw); !errors.Is(err, app.ErrUnauthenticated) {
		t.Fatalf("after 30m idle err = %v, want ErrUnauthenticated", err)
	}
}

func TestAuthenticateGarbageToken(t *testing.T) {
	e := newEnv(t)
	for _, raw := range []string{"", "nope"} {
		if _, _, err := e.svc.Authenticate(context.Background(), raw); !errors.Is(err, app.ErrUnauthenticated) {
			t.Fatalf("Authenticate(%q) err = %v", raw, err)
		}
	}
}

func TestLogoutKillsSession(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	raw, sess, user, _ := e.svc.Login(ctx, e.verifiedCustomer(t), password, domain.RoleCustomer, meta)
	if err := e.svc.Logout(ctx, sess.ID, user, meta); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Authenticate(ctx, raw); !errors.Is(err, app.ErrUnauthenticated) {
		t.Fatalf("after logout err = %v, want ErrUnauthenticated", err)
	}
}
