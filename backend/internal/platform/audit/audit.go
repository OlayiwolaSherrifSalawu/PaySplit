// Package audit writes a customer's own sensitive changes to the
// append-only audit_events table (FR-26). Callers pass their OWN open
// transaction, so a change and its audit row commit or roll back together.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Customer records that userID did action to one of their own things.
// metadata must hold nothing sensitive: mask account numbers first.
func Customer(ctx context.Context, db DB, userID uuid.UUID, action, targetType string, targetID uuid.UUID, metadata map[string]any) error {
	if metadata == nil {
		metadata = map[string]any{}
	}
	b, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("audit: %s: %w", action, err)
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_events (actor_user_id, actor_role, action, target_type, target_id, metadata)
		VALUES ($1, 'customer', $2, $3, $4, $5)`, userID, action, targetType, targetID.String(), b)
	return err
}
