// Package postgres implements the payments app's Store with sqlc queries.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres/paymentsdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
)

type Store struct{ q *paymentsdb.Queries }

var _ app.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store { return &Store{q: paymentsdb.New(pool)} }

func (s *Store) SalaryDay(ctx context.Context, userID uuid.UUID) (int, error) {
	day, err := s.q.GetSalaryDay(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, app.ErrNotFound
	}
	return int(day), err
}

func (s *Store) SetSalaryDay(ctx context.Context, userID uuid.UUID, day int, now time.Time) error {
	return s.q.UpsertSalaryDay(ctx, paymentsdb.UpsertSalaryDayParams{UserID: userID, Day: int32(day), UpdatedAt: now})
}
