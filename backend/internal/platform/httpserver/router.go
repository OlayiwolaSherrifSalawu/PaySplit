// Package httpserver wires every HTTP route PaySplit serves: health checks,
// the JSON API under /api, and the embedded React app for everything else.
package httpserver

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Pinger is the one thing the health check needs from the database.
// *pgxpool.Pool satisfies it; tests use a fake. Depending on a tiny
// interface instead of the concrete pool keeps this package testable
// without a real Postgres.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the router's dependencies, passed in explicitly (no globals).
type Deps struct {
	DB     Pinger
	Static fs.FS // the built React app (index.html + assets/)
	Logger *slog.Logger
	// Mount registers the bounded contexts' JSON routes under /api.
	Mount func(api chi.Router)
	// Production turns on HTTPS-only headers (HSTS).
	Production bool
}

// NewRouter builds the HTTP handler for the whole application.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)    // tag each request so log lines can be correlated
	r.Use(requestLogger(d.Logger)) // outside the recoverer, so panics are logged as 500s too
	r.Use(recoverer(d.Logger))     // a panic in one handler becomes a 500, not a crashed server
	r.Use(securityHeaders(d.Production))

	r.Get("/healthz", healthz(d.DB))

	// Everything under /api is JSON — including "not found". Without this,
	// an unknown API path would fall through to index.html and the frontend
	// would try to parse HTML as JSON.
	r.Route("/api", func(api chi.Router) {
		// API responses carry personal data: never store them in a browser
		// or proxy cache. (Static assets keep their long-lived caching.)
		api.Use(noStore)
		if d.Mount != nil {
			d.Mount(api)
		}
		// chi doesn't run api.Use middleware for NotFound, so wrap it too.
		api.NotFound(noStore(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			WriteError(w, http.StatusNotFound, "not_found", "No such API endpoint.", nil)
		})).ServeHTTP)
	})

	// Any other path belongs to the React app.
	r.NotFound(spaHandler(d.Static))
	return crossOriginProtection(r)
}

func healthz(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Never let a slow database hang the health check forever.
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			WriteJSON(w, http.StatusServiceUnavailable, healthBody{Status: "degraded", DB: "error"})
			return
		}
		WriteJSON(w, http.StatusOK, healthBody{Status: "ok", DB: "ok"})
	}
}

// healthBody is a struct (not a map) so the JSON key order is fixed.
type healthBody struct {
	Status string `json:"status"`
	DB     string `json:"db"`
}

// spaHandler serves real files (e.g. /assets/app.js) when they exist and
// index.html for every other path, so a browser refresh on /dashboard
// still loads the app and React Router draws the right page.
func spaHandler(static fs.FS) http.HandlerFunc {
	files := http.FileServerFS(static)

	return func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" {
			if info, err := fs.Stat(static, name); err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
			// assets/ only holds build output (JS, CSS, images), never pages.
			// A missing one is a real 404, not a route for React Router.
			if strings.HasPrefix(name, "assets/") {
				http.NotFound(w, r)
				return
			}
		}

		index, err := fs.ReadFile(static, "index.html")
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "frontend not built", http.StatusServiceUnavailable)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// index.html must never be cached: it points at the current hashed
		// asset files, and a stale copy would load an old version of the app.
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	}
}

// requestLogger logs one structured line per request after it finishes.
func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.Info("http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
