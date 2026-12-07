package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
)

// These tests check rules the DATABASE enforces, so they hold even if
// application code has a bug.

const insertUser = `INSERT INTO users (first_name, last_name, email, password_hash)
VALUES ('Ada', 'Obi', $1, 'x') ON CONFLICT (email) DO NOTHING RETURNING id`

func TestEmailUniqueIgnoresCase(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	email := dbtest.UniqueEmail(t)

	var id string
	if err := pool.QueryRow(ctx, insertUser, email).Scan(&id); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	// Same address, different case: citext makes it the same value, so the
	// unique constraint fires and ON CONFLICT DO NOTHING returns no row.
	err := pool.QueryRow(ctx, insertUser, strings.ToUpper(email)).Scan(&id)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("second insert err = %v, want pgx.ErrNoRows", err)
	}
}

func TestAuditEventsAppendOnly(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()

	var id int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO audit_events (action) VALUES ('test.append_only') RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("insert: %v", err)
	}
	_, err := pool.Exec(ctx, `UPDATE audit_events SET action = 'tampered' WHERE id = $1`, id)
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("update err = %v, want append-only error", err)
	}
	_, err = pool.Exec(ctx, `DELETE FROM audit_events WHERE id = $1`, id)
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("delete err = %v, want append-only error", err)
	}
}

func TestRoleCheck(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(context.Background(),
		`INSERT INTO users (first_name, last_name, email, password_hash, role)
		 VALUES ('Eve', 'X', $1, 'x', 'superuser')`, dbtest.UniqueEmail(t))
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" { // check_violation
		t.Fatalf("err = %v, want check_violation 23514", err)
	}
}
