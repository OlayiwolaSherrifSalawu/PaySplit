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

// requestMeta extracts who-and-where for the audit log and rate limits.
func (h *Handler) requestMeta(r *http.Request) app.RequestMeta {
	ip, ua := RequestMeta(r, h.proxyHops)
	return app.RequestMeta{IP: ip, UserAgent: ua}
}

// RequestMeta returns the caller's IP (trusting `hops` proxies) and a
// length-capped User-Agent. Other contexts' HTTP adapters use it so every
// audit row records the client the same way.
func RequestMeta(r *http.Request, hops int) (ip, userAgent string) {
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	return clientIP(r, hops), ua
}

// clientIP returns the caller's IP address.
//
// Each proxy in front of us appends the address it received the request
// from to X-Forwarded-For. Anything to the left of those entries was
// written by the client and can be faked. So with `hops` trusted proxies,
// the client is the entry `hops` places from the right. With hops = 0 (no
// trusted proxy), the header is ignored and the TCP peer is used.
// If the header is missing, too short or garbled, fall back to the TCP peer
// rather than trust anything the client wrote.
func clientIP(r *http.Request, hops int) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if hops <= 0 {
		return peer
	}
	var entries []string
	for _, line := range r.Header.Values("X-Forwarded-For") {
		for _, e := range strings.Split(line, ",") {
			entries = append(entries, strings.TrimSpace(e))
		}
	}
	if len(entries) < hops {
		return peer
	}
	ip := net.ParseIP(entries[len(entries)-hops])
	if ip == nil {
		return peer
	}
	return ip.String()
}
