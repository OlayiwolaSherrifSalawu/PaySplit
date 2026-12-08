package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("payments: not found")

// Store persists payments data (M2: the salary day only).
type Store interface {
	SalaryDay(ctx context.Context, userID uuid.UUID) (int, error) // ErrNotFound when unset
	SetSalaryDay(ctx context.Context, userID uuid.UUID, day int, now time.Time) error
}

// ValidationError carries one message per invalid field.
type ValidationError struct{ Fields map[string]string }

func (e ValidationError) Error() string { return "invalid salary schedule" }
