package identityhttp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
)

// Principal is the signed-in caller, available to every handler.
type Principal struct {
	Session app.Session
	User    domain.User
}

type ctxKey struct{}

// PrincipalFrom returns the signed-in caller, if any.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// Authenticate resolves the session cookie on every API request. It never
// rejects by itself: an anonymous request continues without a Principal,
// and RequireAuth / RequireRole decide what needs one.
func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(h.cookie.Name)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		sess, user, err := h.svc.Authenticate(r.Context(), c.Value)
		if errors.Is(err, app.ErrUnauthenticated) {
			h.cookie.clear(w) // stale or revoked: tell the browser to drop it
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			h.writeErr(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, Principal{Session: sess, User: user})))
	})
}

// RequireAuth answers 401 when nobody is signed in.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := PrincipalFrom(r.Context()); !ok {
			httpserver.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Please sign in.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole answers 403 when the signed-in user lacks the role. The check
// runs on the server for every request; hiding buttons in the UI is only a
// convenience, never the protection.
func RequireRole(role domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				httpserver.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Please sign in.", nil)
				return
			}
			if p.User.Role != role {
				httpserver.WriteError(w, http.StatusForbidden, "forbidden", "You don't have access to this.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requestMeta extracts who-and-where for the audit log. X-Forwarded-For is
// set by Render's proxy; its first entry can be influenced by the client, so
// it's recorded for auditing only and never used for security decisions.
func requestMeta(r *http.Request) app.RequestMeta {
	ip := ""
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip = strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if ip == "" {
		ip, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	return app.RequestMeta{IP: ip, UserAgent: ua}
}
