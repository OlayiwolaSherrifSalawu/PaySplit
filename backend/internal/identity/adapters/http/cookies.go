// Package identityhttp exposes the identity use cases as JSON endpoints and
// provides the session middleware other contexts use to know who is calling.
package identityhttp

import (
	"net/http"
	"time"
)

// CookieConfig controls the session cookie.
type CookieConfig struct {
	Name   string
	Secure bool
}

// CookieConfigFor picks production or development settings.
//
// The __Host- prefix makes the browser refuse the cookie unless it is
// Secure, Path=/ and has no Domain, so no other subdomain can plant or
// overwrite it. It needs HTTPS, so local development uses a plain name.
func CookieConfigFor(production bool) CookieConfig {
	if production {
		return CookieConfig{Name: "__Host-ps_session", Secure: true}
	}
	return CookieConfig{Name: "ps_session", Secure: false}
}

func (c CookieConfig) set(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: c.Name, Value: token, Path: "/", Expires: expires,
		HttpOnly: true,                    // JavaScript can't read it, so XSS can't steal it
		Secure:   c.Secure,                // HTTPS only
		SameSite: http.SameSiteStrictMode, // never sent on requests started by other sites
	})
}

func (c CookieConfig) clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: c.Name, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteStrictMode,
	})
}
