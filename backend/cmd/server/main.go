package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"github.com/JesuYiwola/paysplit/backend/internal/httpapi"
	"github.com/JesuYiwola/paysplit/backend/internal/webui"
)

// noDB is a temporary stand-in until Task 2 wires the real Postgres pool.
type noDB struct{}

func (noDB) Ping(context.Context) error { return nil }

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	handler := httpapi.NewRouter(httpapi.Deps{
		DB:     noDB{},
		Static: webui.Dist(),
		Logger: logger,
	})

	logger.Info("listening", "addr", ":8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
