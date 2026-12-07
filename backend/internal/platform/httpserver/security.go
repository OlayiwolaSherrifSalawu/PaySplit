package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

// securityHeaders sets browser protections on every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff") // don't guess content types
		// Verify and reset pages carry a token in their URL; never leak it
		// to another site through the Referer header.
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY") // no clickjacking via iframes
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// recoverer turns a panic into a JSON 500 and logs it with the request ID
// through our structured logger (chi's Recoverer logs elsewhere).
func recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					if v == http.ErrAbortHandler {
						panic(v)
					}
					log.Error("panic", "err", v, "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()))
					WriteError(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// crossOriginProtection rejects unsafe (POST, PUT, ...) requests that a
// browser marks as cross-site, before any handler runs. It's Go's built-in
// CSRF defence (Sec-Fetch-Site, falling back to Origin vs Host).
func crossOriginProtection(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusForbidden, "cross_origin", "Cross-site request blocked.", nil)
	}))
	return cop.Handler(next)
}
