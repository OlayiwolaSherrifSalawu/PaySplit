package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// Failed-login limits. Only FAILURES count: every attempt reserves a slot
// before the (slow) password check, and a correct password releases it, so
// a user who types the right password is never slowed down.
//
//   - Per email + IP, 5 per 15 minutes: the strict lockout. Keyed on the IP
//     too, so an attacker elsewhere can't lock the real owner out.
//   - Per IP, 20 per 15 minutes across all emails: stops credential stuffing
//     (one password tried on many emails).
//   - Per email, 30 per hour from anywhere: bounds a distributed guessing
//     attack on one account.
var (
	loginWindows      = []window{{15 * time.Minute, 5}}
	loginIPWindows    = []window{{15 * time.Minute, 20}}
	loginEmailWindows = []window{{time.Hour, 30}}
)

// loginLimits lists the limits in a FIXED order (email+IP, IP, email): every
// request takes the advisory locks in that order, so none can deadlock.
func loginLimits(email, ip string) []limit {
	if email == "" { // unparseable email: still counts against the IP
		return []limit{{"login_failed_ip", ip, loginIPWindows}}
	}
	return []limit{
		{"login_failed", email + "|" + ip, loginWindows},
		{"login_failed_ip", ip, loginIPWindows},
		{"login_failed_email", email, loginEmailWindows},
	}
}

// touchEvery limits last_seen_at writes to one per minute per session,
// instead of one write on every request.
const touchEvery = time.Minute

// Login checks credentials for the given role's door and starts a session.
// It returns the raw token for the cookie; only its hash is stored.
//
// Customers and admins have separate doors: a role mismatch looks exactly
// like a wrong password, so neither can sign in through the other's page.
func (s *Service) Login(ctx context.Context, rawEmail, password string, want domain.Role, meta RequestMeta) (string, Session, domain.User, error) {
	now := s.Now()
	email, emailErr := domain.NormalizeEmail(rawEmail)
	if emailErr != nil {
		email = ""
	}
	// Reserve the failure slots BEFORE the slow check: a burst of
	// simultaneous guesses gets exactly as many tries as the limit allows.
	reserved, err := s.reserve(ctx, loginLimits(email, meta.IP))
	if err != nil {
		return "", Session{}, domain.User{}, err
	}
	if emailErr != nil {
		_, _ = s.Hasher.Verify(s.dummyPHC, password) // same cost as a real attempt
		return "", Session{}, domain.User{}, ErrInvalidCredentials
	}

	user, phc, err := s.Store.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", Session{}, domain.User{}, err
	}
	found := err == nil
	if !found {
		phc = s.dummyPHC // still pay the Argon2 cost: unknown emails mustn't be faster
	}
	ok, err := s.Hasher.Verify(phc, password)
	if err != nil {
		return "", Session{}, domain.User{}, err
	}
	if !found || !ok || user.Role != want {
		return "", Session{}, domain.User{}, s.auditFailedLogin(ctx, email, want, meta, now)
	}
	// The password was right: hand back the reserved failure slots.
	if err := s.Store.DeleteRateEvents(ctx, reserved); err != nil {
		return "", Session{}, domain.User{}, err
	}
	if user.Closed() {
		return "", Session{}, domain.User{}, ErrAccountClosed
	}
	if want == domain.RoleCustomer && !user.EmailVerified() {
		return "", Session{}, domain.User{}, ErrEmailNotVerified
	}

	raw, hash, err := domain.NewToken()
	if err != nil {
		return "", Session{}, domain.User{}, err
	}
	sess := Session{
		UserID: user.ID, TokenHash: hash, Role: user.Role, CreatedAt: now, LastSeenAt: now,
		ExpiresAt: now.Add(domain.PolicyFor(user.Role).Absolute), IP: meta.IP, UserAgent: meta.UserAgent,
	}
	action := "auth.login_succeeded"
	if user.Role == domain.RoleAdmin {
		action = "admin.login_succeeded"
	}
	err = s.Store.InTx(ctx, func(tx Tx) error {
		id, err := tx.CreateSession(ctx, sess)
		if err != nil {
			return err
		}
		sess.ID = id
		return tx.Audit(ctx, AuditEvent{ActorUserID: &user.ID, ActorRole: string(user.Role), Action: action,
			TargetType: "session", TargetID: id.String(), Meta: meta, At: now})
	})
	if err != nil {
		return "", Session{}, domain.User{}, err
	}
	return raw, sess, user, nil
}

// auditFailedLogin audits the failure (it was already counted by the
// reservation), then returns the one generic error every failure gets.
// door is the login page used (customer or admin), so the audit log shows
// attempts on the admin page separately.
func (s *Service) auditFailedLogin(ctx context.Context, email string, door domain.Role, meta RequestMeta, now time.Time) error {
	err := s.Store.Audit(ctx, AuditEvent{Action: "auth.login_failed", Meta: meta, At: now,
		Metadata: map[string]any{"email": email, "door": string(door)}})
	if err != nil {
		return err
	}
	return ErrInvalidCredentials
}

// Authenticate turns a cookie token into the signed-in session and user.
// Expired sessions are deleted on sight.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (Session, domain.User, error) {
	if rawToken == "" {
		return Session{}, domain.User{}, ErrUnauthenticated
	}
	sess, user, err := s.Store.SessionByTokenHash(ctx, domain.HashToken(rawToken))
	if errors.Is(err, ErrNotFound) {
		return Session{}, domain.User{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, domain.User{}, err
	}
	now := s.Now()
	if user.Closed() || domain.PolicyFor(sess.Role).Expired(sess.CreatedAt, sess.LastSeenAt, now) {
		if err := s.Store.DeleteSession(ctx, sess.ID); err != nil {
			return Session{}, domain.User{}, err
		}
		return Session{}, domain.User{}, ErrUnauthenticated
	}
	if now.Sub(sess.LastSeenAt) >= touchEvery {
		if err := s.Store.TouchSession(ctx, sess.ID, now); err != nil {
			return Session{}, domain.User{}, err
		}
		sess.LastSeenAt = now
	}
	return sess, user, nil
}

// Logout ends one session immediately: the row is gone, so the cookie is
// worthless even if someone copied it.
func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID, actor domain.User, meta RequestMeta) error {
	now := s.Now()
	return s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.DeleteSession(ctx, sessionID); err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{ActorUserID: &actor.ID, ActorRole: string(actor.Role), Action: "auth.logout",
			TargetType: "session", TargetID: sessionID.String(), Meta: meta, At: now})
	})
}
