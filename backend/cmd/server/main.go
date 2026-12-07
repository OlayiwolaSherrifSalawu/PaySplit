package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/config"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/webui"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// run holds the real startup sequence. Returning an error (instead of calling
// os.Exit deep inside) lets deferred cleanup like pool.Close() actually run.
func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	// ctx is cancelled when Render (or Ctrl-C) asks us to stop.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	pool, err := database.Connect(startCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Fail fast: never serve traffic against a schema the code doesn't expect.
	if err := database.Migrate(startCtx, pool); err != nil {
		return err
	}
	logger.Info("database ready")

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: httpserver.NewRouter(httpserver.Deps{
			DB:     pool,
			Static: webui.Dist(),
			Logger: logger,
		}),
		// Without this, a client that sends headers very slowly can hold a
		// connection open forever (the "Slowloris" attack).
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", srv.Addr, "env", cfg.AppEnv)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		// Graceful shutdown: stop accepting new requests, let in-flight ones
		// finish (up to 10s). Matters once requests are moving money.
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	return nil
}
