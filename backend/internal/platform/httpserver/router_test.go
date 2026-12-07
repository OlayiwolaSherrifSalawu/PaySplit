package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// fakePinger lets tests decide whether "the database" is up or down
// without needing a real Postgres.
type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func newTestRouter(dbErr error) http.Handler {
	static := fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log('app')")},
	}
	return NewRouter(Deps{
		DB:     fakePinger{err: dbErr},
		Static: static,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthzOK(t *testing.T) {
	rec := get(t, newTestRouter(nil), "/healthz")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok","db":"ok"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestHealthzDBDown(t *testing.T) {
	rec := get(t, newTestRouter(errors.New("connection refused")), "/healthz")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"degraded","db":"error"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestSPAFallback(t *testing.T) {
	rec := get(t, newTestRouter(nil), "/dashboard")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<html>app</html>") {
		t.Fatalf("body = %q, want index.html", rec.Body.String())
	}
}

func TestStaticAsset(t *testing.T) {
	rec := get(t, newTestRouter(nil), "/assets/app.js")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "console.log('app')" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

// After a deploy, a browser holding an old index.html may request an asset
// hash that no longer exists. Answering with index.html (200, text/html)
// would make the browser try to run HTML as JavaScript; a 404 is honest.
func TestMissingAssetIs404(t *testing.T) {
	rec := get(t, newTestRouter(nil), "/assets/index-OLDHASH.js")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestUnknownAPIIsJSON404(t *testing.T) {
	rec := get(t, newTestRouter(nil), "/api/nope")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	// Every API error uses the same shape: {"error": code, "message": text}.
	var body ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error != "not_found" || body.Message == "" {
		t.Fatalf("body = %s", rec.Body)
	}
}
