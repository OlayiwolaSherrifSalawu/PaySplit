// Package app holds the identity use cases (register, verify, login, ...).
// It depends only on the domain and on the interfaces ("ports") below; the
// adapters package supplies Postgres and Argon2 implementations.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
)

// ErrNotFound is returned by store lookups that match nothing.
var ErrNotFound = errors.New("not found")

// ErrEmailTaken is returned by CreateAdmin when the email already exists.
var ErrEmailTaken = errors.New("email already registered")

type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(phc, password string) (bool, error)
}

// Store gives non-transactional access through its embedded Tx, and InTx
// runs fn in one database transaction: all of it commits or none of it.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(Tx) error) error
}

type Tx interface {
	// CreateUser returns created=false (and the existing user) when the
	// email is already registered. It never fails on a duplicate.
	CreateUser(ctx context.Context, u NewUser) (user domain.User, created bool, err error)
	// CreateAdmin inserts a verified admin, or returns ErrEmailTaken.
	CreateAdmin(ctx context.Context, u NewUser) (domain.User, error)
	UserByEmail(ctx context.Context, email string) (domain.User, string, error) // user, password PHC
	UserByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	MarkEmailVerified(ctx context.Context, id uuid.UUID, at time.Time) error
	SetPassword(ctx context.Context, id uuid.UUID, phc string, at time.Time) error

	CreateEmailToken(ctx context.Context, userID uuid.UUID, purpose domain.TokenPurpose, hash []byte, createdAt, expiresAt time.Time) error
	// ConsumeEmailToken atomically marks an unexpired, unused token as used
	// and returns its user, or ErrNotFound.
	ConsumeEmailToken(ctx context.Context, hash []byte, purpose domain.TokenPurpose, now time.Time) (uuid.UUID, error)

	CreateSession(ctx context.Context, s Session) (uuid.UUID, error)
	SessionByTokenHash(ctx context.Context, hash []byte) (Session, domain.User, error)
	TouchSession(ctx context.Context, id uuid.UUID, at time.Time) error
	DeleteSession(ctx context.Context, id uuid.UUID) error
	DeleteUserSessions(ctx context.Context, userID uuid.UUID) error
	// LockMoney takes the customer's salary account lock until the
	// transaction ends. Everything that moves their money takes it first,
	// so closing can't interleave with money arriving or leaving.
	LockMoney(ctx context.Context, userID uuid.UUID) error
	// CloseUser marks the account closed (FR-25); nothing is deleted.
	CloseUser(ctx context.Context, id uuid.UUID, at time.Time) error
	// DeleteOtherSessions signs the user out everywhere except keep.
	DeleteOtherSessions(ctx context.Context, userID, keep uuid.UUID) error
	// UpdateProfile saves names, and the phone when setPhone ("" clears it).
	UpdateProfile(ctx context.Context, id uuid.UUID, first, last string, setPhone bool, phone string, at time.Time) (domain.User, error)

	CountRateEvents(ctx context.Context, action, key string, since time.Time) (int, error)
	OldestRateEventSince(ctx context.Context, action, key string, since time.Time) (time.Time, error)
	RecordRateEvent(ctx context.Context, action, key string, at time.Time) error
	// LockRateKey serialises limit checks for (action, key) until the
	// transaction ends, so count-then-record is atomic.
	LockRateKey(ctx context.Context, action, key string) error
	// ReserveRateEvent records an event and returns its id, so it can be
	// released (DeleteRateEvents) if the attempt turns out to be legitimate.
	ReserveRateEvent(ctx context.Context, action, key string, at time.Time) (int64, error)
	DeleteRateEvents(ctx context.Context, ids []int64) error
	// ConsumeUserTokens voids every unused token of this purpose for the user.
	ConsumeUserTokens(ctx context.Context, userID uuid.UUID, purpose domain.TokenPurpose, now time.Time) error

	Audit(ctx context.Context, e AuditEvent) error
	// EnqueueEmail adds an email job in the SAME transaction (outbox).
	EnqueueEmail(ctx context.Context, job EmailJob) error
}

type NewUser struct {
	FirstName, LastName, Email, PasswordHash string
	At                                       time.Time
}

// RequestMeta is who-and-where for the audit log.
type RequestMeta struct {
	IP, UserAgent string
}

type AuditEvent struct {
	ActorUserID *uuid.UUID
	ActorRole   string
	Action      string
	TargetType  string
	TargetID    string
	Meta        RequestMeta
	Metadata    map[string]any
	At          time.Time
}

// EmailJob mirrors notifications' job payload field for field; the JSON
// tags are the contract between the two contexts.
type EmailJob struct {
	To       string            `json:"to"`
	ToName   string            `json:"toName"`
	Template string            `json:"template"`
	Data     map[string]string `json:"data"`
}
