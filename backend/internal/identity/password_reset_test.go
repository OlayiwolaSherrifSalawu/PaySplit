package identity_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

const newPassword = "NewSalary2027"

// resetToken requests a reset and returns the token from the queued email.
func (e *env) resetToken(t *testing.T, email string) string {
	t.Helper()
	if err := e.svc.ForgotPassword(context.Background(), email, meta); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	jobs := e.emailJobs(t, email)
	last := jobs[len(jobs)-1]
	if last.Template != "reset_password" {
		t.Fatalf("last job template = %q, want reset_password", last.Template)
	}
	return tokenFrom(t, last.Data["link"])
}

func TestForgotPasswordQueuesResetEmail(t *testing.T) {
	e := newEnv(t)
	email := e.verifiedCustomer(t)
	_ = e.resetToken(t, email)
	jobs := e.emailJobs(t, email)
	if link := jobs[len(jobs)-1].Data["link"]; !strings.HasPrefix(link, baseURL+"/reset-password?token=") {
		t.Fatalf("link = %q", link)
	}
}

func TestForgotPasswordAdminGetsAdminLink(t *testing.T) {
	e := newEnv(t)
	email := e.adminUser(t)
	_ = e.resetToken(t, email)
	jobs := e.emailJobs(t, email)
	if link := jobs[len(jobs)-1].Data["link"]; !strings.HasPrefix(link, baseURL+"/admin/reset-password?token=") {
		t.Fatalf("link = %q", link)
	}
}

func TestForgotPasswordUnknownEmailIsSilent(t *testing.T) {
	e := newEnv(t)
	email := dbtest.UniqueEmail(t)
	if err := e.svc.ForgotPassword(context.Background(), email, meta); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if n := len(e.emailJobs(t, email)); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
}

func TestResetPasswordChangesPassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	tok := e.resetToken(t, email)

	if err := e.svc.ResetPassword(ctx, tok, newPassword, newPassword, meta); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta); !errors.Is(err, app.ErrInvalidCredentials) {
		t.Fatalf("old password err = %v, want ErrInvalidCredentials", err)
	}
	if _, _, _, err := e.svc.Login(ctx, email, newPassword, domain.RoleCustomer, meta); err != nil {
		t.Fatalf("new password err = %v", err)
	}
	jobs := e.emailJobs(t, email)
	if jobs[len(jobs)-1].Template != "password_changed" {
		t.Fatalf("last email = %q, want password_changed", jobs[len(jobs)-1].Template)
	}
	// The token is single-use.
	if err := e.svc.ResetPassword(ctx, tok, "Another2028", "Another2028", meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("reuse err = %v, want ErrInvalidOrExpiredToken", err)
	}
}

func TestResetPasswordRevokesSessions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	raw, _, _, err := e.svc.Login(ctx, email, password, domain.RoleCustomer, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(ctx, e.resetToken(t, email), newPassword, newPassword, meta); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Authenticate(ctx, raw); !errors.Is(err, app.ErrUnauthenticated) {
		t.Fatalf("old session err = %v, want ErrUnauthenticated (stolen sessions must die on reset)", err)
	}
}

func TestResetTokenExpiresAfterOneHour(t *testing.T) {
	e := newEnv(t)
	tok := e.resetToken(t, e.verifiedCustomer(t))
	e.clock.Advance(time.Hour + time.Second)
	if err := e.svc.ResetPassword(context.Background(), tok, newPassword, newPassword, meta); !errors.Is(err, app.ErrInvalidOrExpiredToken) {
		t.Fatalf("err = %v, want ErrInvalidOrExpiredToken", err)
	}
}

func TestResetPasswordWeak(t *testing.T) {
	e := newEnv(t)
	tok := e.resetToken(t, e.verifiedCustomer(t))
	err := e.svc.ResetPassword(context.Background(), tok, "abcdefgh", "abcdefgh", meta)
	var ve app.ValidationError
	if !errors.As(err, &ve) || ve.Fields["password"] == "" {
		t.Fatalf("err = %v, want ValidationError{password}", err)
	}
	// A failed validation must not burn the token.
	if err := e.svc.ResetPassword(context.Background(), tok, newPassword, newPassword, meta); err != nil {
		t.Fatalf("token unusable after a validation error: %v", err)
	}
}

func TestResetPasswordVerifiesEmail(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	_ = e.svc.Register(ctx, validInput(email), meta) // never clicked the verify link
	if err := e.svc.ResetPassword(ctx, e.resetToken(t, email), newPassword, newPassword, meta); err != nil {
		t.Fatal(err)
	}
	u, _, _ := e.store.UserByEmail(ctx, email)
	if !u.EmailVerified() {
		t.Fatal("receiving the reset email proves ownership; email should now be verified")
	}
}

func TestCreateAdminCanLoginAsAdmin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)
	u, err := e.svc.CreateAdmin(ctx, "Ade", "Admin", email, password)
	if err != nil || u.Role != domain.RoleAdmin || !u.EmailVerified() {
		t.Fatalf("CreateAdmin = %+v, %v", u, err)
	}
	if _, _, _, err := e.svc.Login(ctx, email, password, domain.RoleAdmin, meta); err != nil {
		t.Fatalf("admin login: %v", err)
	}
}

func TestCreateAdminRejectsExistingEmailAndWeakPassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	email := e.verifiedCustomer(t)
	if _, err := e.svc.CreateAdmin(ctx, "Ade", "Admin", email, password); !errors.Is(err, app.ErrEmailTaken) {
		t.Fatalf("existing email err = %v, want ErrEmailTaken", err)
	}
	var ve app.ValidationError
	if _, err := e.svc.CreateAdmin(ctx, "Ade", "Admin", dbtest.UniqueEmail(t), "short"); !errors.As(err, &ve) {
		t.Fatalf("weak password err = %v, want ValidationError", err)
	}
}
