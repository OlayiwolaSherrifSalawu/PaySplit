package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

// contentSecurityPolicy lets the page load scripts, styles, images, fonts
// and API calls only from our own origin. If an attacker ever slipped a
// <script> into a page (XSS), the browser would refuse to run it, and
// couldn't send stolen data anywhere else either. It works because the
// Vite build has no inline scripts or styles.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// securityHeaders sets browser protections on every response.
func securityHeaders(production bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", contentSecurityPolicy)
			if production {
				// "Only ever reach this site over HTTPS, for the next year."
				// Stops a network attacker downgrading a later visit to http://.
				h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			h.Set("X-Content-Type-Options", "nosniff") // don't guess content types
			// Verify and reset pages carry a token in their URL; never leak it
			// to another site through the Referer header.
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Frame-Options", "DENY") // no clickjacking via iframes
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			// Only our own pages may use the camera (the selfie step);
			// nothing may use the microphone or location.
			h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
			next.ServeHTTP(w, r)
		})
	}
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
