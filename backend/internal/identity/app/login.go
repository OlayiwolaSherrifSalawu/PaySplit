package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// loginWindows: 5 failed logins per email per 15 minutes. Only FAILURES are
// counted, so a user who types the right password is never slowed down.
var loginWindows = []window{{15 * time.Minute, 5}}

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
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		_, _ = s.Hasher.Verify(s.dummyPHC, password) // same cost as a real attempt
		return "", Session{}, domain.User{}, ErrInvalidCredentials
	}
	if err := s.limited(ctx, s.Store, "login_failed", email, loginWindows); err != nil {
		return "", Session{}, domain.User{}, err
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
		return "", Session{}, domain.User{}, s.recordFailedLogin(ctx, email, want, meta, now)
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

// recordFailedLogin counts the failure toward the lockout and audits it,
// then returns the one generic error every failure gets.
// door is the login page used (customer or admin), so the audit log shows
// attempts on the admin page separately.
func (s *Service) recordFailedLogin(ctx context.Context, email string, door domain.Role, meta RequestMeta, now time.Time) error {
	err := s.Store.InTx(ctx, func(tx Tx) error {
		if err := tx.RecordRateEvent(ctx, "login_failed", email, now); err != nil {
			return err
		}
		return tx.Audit(ctx, AuditEvent{Action: "auth.login_failed", Meta: meta, At: now,
			Metadata: map[string]any{"email": email, "door": string(door)}})
	})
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
	if domain.PolicyFor(sess.Role).Expired(sess.CreatedAt, sess.LastSeenAt, now) {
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
