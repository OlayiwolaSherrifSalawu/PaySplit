package database

import (
	"context"
	"os"
	"testing"
	"time"
)

// Integration test: needs a real Postgres. Run with
//
//	TEST_DATABASE_URL=postgres://paysplit:paysplit@localhost:5432/paysplit?sslmode=disable go test ./internal/database/...
func testURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}
	return url
}

func TestMigrateIsIdempotent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := Connect(ctx, testURL(t))
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer pool.Close()

	// Render restarts the app on every deploy and wake-up, so migrations
	// run many times. The second run must be a no-op, not an error.
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	var one int
	err = pool.QueryRow(ctx, `SELECT 1 FROM pg_extension WHERE extname = 'citext'`).Scan(&one)
	if err != nil {
		t.Fatalf("citext extension not installed: %v", err)
	}
}
