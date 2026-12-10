package identity_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

// Audit M1: the lockout counted failures BEFORE the slow password check and
// recorded them after, so a burst of simultaneous guesses all saw "fewer
// than 5" and every one got a guess. Now each guess reserves its slot
// atomically first: a burst gets exactly 5 guesses.
func TestLoginBurstCannotExceedLockout(t *testing.T) {
	e := newEnv(t)
	email := e.verifiedCustomer(t)
	var invalid, limited atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _, err := e.svc.Login(context.Background(), email, "Wrong2026", domain.RoleCustomer, meta)
			var rl app.RateLimitedError
			switch {
			case errors.Is(err, app.ErrInvalidCredentials):
				invalid.Add(1)
			case errors.As(err, &rl):
				limited.Add(1)
			default:
				t.Errorf("err = %v", err)
			}
		}()
	}
	wg.Wait()
	if invalid.Load() != 5 || limited.Load() != 15 {
		t.Fatalf("guesses checked = %d, rate limited = %d; want 5 and 15", invalid.Load(), limited.Load())
	}
}

// Credential stuffing tries one password on many emails, so a per-email
// lockout never fires. One IP gets 20 failures per 15 minutes in total.
func TestLoginPerIPLimitAcrossEmails(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		if _, _, _, err := e.svc.Login(ctx, dbtest.UniqueEmail(t), "Wrong2026", domain.RoleCustomer, meta); !errors.Is(err, app.ErrInvalidCredentials) {
			t.Fatalf("failure %d: err = %v", i+1, err)
		}
	}
	var rl app.RateLimitedError
	if _, _, _, err := e.svc.Login(ctx, dbtest.UniqueEmail(t), "Wrong2026", domain.RoleCustomer, meta); !errors.As(err, &rl) {
		t.Fatalf("21st email from the same IP: err = %v, want RateLimitedError", err)
	}
}

// The strict 5-guess lockout is per (email, IP), so an attacker can't lock
// the real owner out of their account from somewhere else.
func TestLoginLockoutDoesNotBlockOwnerOnAnotherIP(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	attacker := app.RequestMeta{IP: uniqueIP(), UserAgent: "x"}
	for i := 0; i < 5; i++ {
		_, _, _, _ = e.svc.Login(ctx, email, "Wrong2026", domain.RoleCustomer, attacker)
	}
	if _, _, _, err := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta); err != nil {
		t.Fatalf("owner on their own IP: err = %v, want success", err)
	}
}

// A correct password never uses up the failure budget.
func TestSuccessfulLoginsDoNotCount(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	for i := 0; i < 8; i++ {
		if _, _, _, err := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta); err != nil {
			t.Fatalf("login %d: %v", i+1, err)
		}
	}
}

type countingHasher struct {
	app.PasswordHasher
	hashes atomic.Int32
}

func (c *countingHasher) Hash(pw string) (string, error) {
	c.hashes.Add(1)
	return c.PasswordHasher.Hash(pw)
}

// Hashing is the expensive part of sign-up. A throttled request must be
// refused before it costs a hash, or sign-up spam can exhaust the CPU.
func TestRegisterThrottledBeforeHashing(t *testing.T) {
	e := newEnv(t)
	h := &countingHasher{PasswordHasher: argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}}
	svc, err := app.NewService(e.store, h, e.clock.Now, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	h.hashes.Store(0) // ignore the timing dummy hashed at startup
	email := dbtest.UniqueEmail(t)
	if err := svc.Register(context.Background(), validInput(email), meta); err != nil {
		t.Fatal(err)
	}
	var rl app.RateLimitedError
	if err := svc.Register(context.Background(), validInput(email), meta); !errors.As(err, &rl) {
		t.Fatalf("second register within a minute: err = %v, want RateLimitedError", err)
	}
	if n := h.hashes.Load(); n != 1 {
		t.Fatalf("hashes = %d, want 1 (the throttled request must not hash)", n)
	}
}

// Audit L4: after a successful reset, every other outstanding reset link for
// that user stops working (an older email may sit in a shared mailbox).
func TestResetVoidsOtherResetLinks(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	older := e.resetToken(t, email)
	e.clock.Advance(2 * time.Minute) // past the 1-per-minute email throttle
	newer := e.resetToken(t, email)
	if err := e.svc.ResetPassword(ctx, newer, newPassword, newPassword, meta); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(ctx, older, "Another2028", "Another2028", meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("older link err = %v, want ErrInvalidOrExpiredToken", err)
	}
}

// A reset with a bad token must be refused before it costs a hash, or the
// unauthenticated reset endpoint becomes a way to burn the server's CPU.
func TestResetWithBadTokenDoesNotHash(t *testing.T) {
	e := newEnv(t)
	h := &countingHasher{PasswordHasher: argon2.Hasher{Memory: 1024, Time: 1, Threads: 1}}
	svc, err := app.NewService(e.store, h, e.clock.Now, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	h.hashes.Store(0)
	if err := svc.ResetPassword(context.Background(), "not-a-real-token", "Another2028", "Another2028", meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("err = %v, want ErrInvalidOrExpiredToken", err)
	}
	if n := h.hashes.Load(); n != 0 {
		t.Fatalf("hashes = %d, want 0", n)
	}
}
