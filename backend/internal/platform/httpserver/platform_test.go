package httpserver

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
)

func TestSecurityHeaders(t *testing.T) {
	h := newTestRouter(nil)
	for _, path := range []string{"/healthz", "/", "/api/nope"} {
		rec := get(t, h, path)
		for k, want := range map[string]string{
			"X-Content-Type-Options": "nosniff",
			"Referrer-Policy":        "no-referrer",
			"X-Frame-Options":        "DENY",
			// Only this site may use the camera (the selfie); nothing may use
			// the microphone or location.
			"Permissions-Policy": "camera=(self), microphone=(), geolocation=()",
		} {
			if got := rec.Header().Get(k); got != want {
				t.Errorf("%s: %s = %q, want %q", path, k, got, want)
			}
		}
		csp := rec.Header().Get("Content-Security-Policy")
		for _, d := range []string{"default-src 'self'", "script-src 'self'", "object-src 'none'", "frame-ancestors 'none'"} {
			if !strings.Contains(csp, d) {
				t.Errorf("%s: CSP %q lacks %q", path, csp, d)
			}
		}
		if hsts := rec.Header().Get("Strict-Transport-Security"); hsts != "" {
			t.Errorf("%s: HSTS %q sent outside production", path, hsts)
		}
	}
}

// HSTS tells browsers "only ever use HTTPS here". It's production-only:
// local development runs on plain http://localhost.
func TestHSTSInProduction(t *testing.T) {
	h := NewRouter(Deps{
		DB: fakePinger{}, Static: fstest.MapFS{"index.html": {Data: []byte("<html></html>")}},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Production: true,
	})
	if got := get(t, h, "/").Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Fatalf("HSTS = %q", got)
	}
}

func routerWithMount(mount func(chi.Router)) http.Handler {
	return NewRouter(Deps{
		DB:     fakePinger{},
		Static: fstest.MapFS{"index.html": {Data: []byte("<html></html>")}},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Mount:  mount,
	})
}

func TestMountedAPIRoutesAndCrossOriginProtection(t *testing.T) {
	h := routerWithMount(func(api chi.Router) {
		api.Post("/echo", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/echo", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same-origin POST = %d, want 204", rec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/echo", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"cross_origin"`) {
		t.Fatalf("cross-site POST = %d %s, want 403 JSON cross_origin", rec.Code, rec.Body)
	}
}

func TestPanicBecomesJSON500(t *testing.T) {
	h := routerWithMount(func(api chi.Router) {
		api.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	})
	rec := get(t, h, "/api/boom")
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"internal_error"`) {
		t.Fatalf("panic = %d %s, want 500 internal_error", rec.Code, rec.Body)
	}
}

func TestDecodeJSON(t *testing.T) {
	type in struct {
		Email string `json:"email"`
	}
	cases := []struct {
		name, ctype, body string
		wantStatus        int
	}{
		{"ok", "application/json", `{"email":"a@x.com"}`, 0},
		{"charset ok", "application/json; charset=utf-8", `{"email":"a@x.com"}`, 0},
		{"form", "application/x-www-form-urlencoded", `email=a`, http.StatusUnsupportedMediaType},
		{"unknown field", "application/json", `{"email":"a@x.com","admin":true}`, http.StatusBadRequest},
		{"two objects", "application/json", `{"email":"a"}{"email":"b"}`, http.StatusBadRequest},
		{"too big", "application/json", `{"email":"` + strings.Repeat("a", 1<<20) + `"}`, http.StatusRequestEntityTooLarge},
		{"broken", "application/json", `{"email":`, http.StatusBadRequest},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
		req.Header.Set("Content-Type", c.ctype)
		rec := httptest.NewRecorder()
		var v in
		ok := DecodeJSON(rec, req, &v)
		if c.wantStatus == 0 {
			if !ok || v.Email != "a@x.com" {
				t.Errorf("%s: ok=%v v=%+v", c.name, ok, v)
			}
			continue
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if ok || rec.Code != c.wantStatus || body["error"] == nil {
			t.Errorf("%s: ok=%v status=%d body=%s, want %d with error code", c.name, ok, rec.Code, rec.Body, c.wantStatus)
		}
	}
}

func TestWriteErrorShape(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusBadRequest, "validation_failed", "Please fix the highlighted fields.", map[string]string{"email": "bad"})
	if rec.Body.String() != `{"error":"validation_failed","message":"Please fix the highlighted fields.","fields":{"email":"bad"}}`+"\n" {
		t.Fatalf("body = %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	WriteError(rec, http.StatusNotFound, "not_found", "Not found.", nil)
	if strings.Contains(rec.Body.String(), "fields") {
		t.Fatalf("fields should be omitted when empty: %s", rec.Body)
	}
}

// API responses carry personal data (name, email, KYC status): browsers and
// proxies must not store them. The SPA's own assets keep their caching.
func TestAPIResponsesNotCached(t *testing.T) {
	h := newTestRouter(nil)
	if got := get(t, h, "/api/nope").Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("/api Cache-Control = %q, want no-store", got)
	}
	if got := get(t, h, "/assets/app.js").Header().Get("Cache-Control"); got == "no-store" {
		t.Errorf("static asset must not be no-store")
	}
}
