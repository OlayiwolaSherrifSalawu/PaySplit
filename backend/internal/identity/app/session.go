package app

import (
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// Session is a signed-in browser. TokenHash is SHA-256 of the cookie value;
// the raw token is never stored.
type Session struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	TokenHash  []byte
	Role       domain.Role
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IP         string
	UserAgent  string
}
