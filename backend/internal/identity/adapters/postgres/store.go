// Package postgres implements the identity app's Store port on top of the
// sqlc-generated queries. It translates between database rows and domain
// types, and between pgx errors and app errors.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres/sqlcdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/domain"
	ledgerpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/adapters/postgres"
	ledger "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/ledger/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs"
)

// Store is the pool-backed (non-transactional) store.
type Store struct {
	*tx
	pool *pgxpool.Pool
}

var _ app.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{tx: &tx{q: sqlcdb.New(pool), db: pool}, pool: pool}
}

// InTx runs fn in one transaction: commit if fn returns nil, else roll back.
func (s *Store) InTx(ctx context.Context, fn func(app.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(t pgx.Tx) error {
		return fn(&tx{q: sqlcdb.New(t), db: t})
	})
}

// tx implements app.Tx against either the pool or an open transaction.
type tx struct {
	q  *sqlcdb.Queries
	db jobs.DBTX
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNotFound
	}
	return err
}

func toUser(u sqlcdb.User) domain.User {
	return domain.User{
		ID: u.ID, FirstName: u.FirstName, LastName: u.LastName, Email: u.Email, Phone: deref(u.Phone),
		Role: domain.Role(u.Role), EmailVerifiedAt: u.EmailVerifiedAt, ClosedAt: u.ClosedAt, CreatedAt: u.CreatedAt,
	}
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (t *tx) CreateUser(ctx context.Context, u app.NewUser) (domain.User, bool, error) {
	row, err := t.q.CreateUser(ctx, sqlcdb.CreateUserParams{
		FirstName: u.FirstName, LastName: u.LastName, Email: u.Email, PasswordHash: u.PasswordHash, CreatedAt: u.At,
	})
	if errors.Is(err, pgx.ErrNoRows) { // ON CONFLICT DO NOTHING: already registered
		existing, err := t.q.GetUserByEmail(ctx, u.Email)
		if err != nil {
			return domain.User{}, false, err
		}
		return toUser(existing), false, nil
	}
	if err != nil {
		return domain.User{}, false, err
	}
	return toUser(row), true, nil
}

func (t *tx) CreateAdmin(ctx context.Context, u app.NewUser) (domain.User, error) {
	row, err := t.q.CreateAdmin(ctx, sqlcdb.CreateAdminParams{
		FirstName: u.FirstName, LastName: u.LastName, Email: u.Email, PasswordHash: u.PasswordHash, EmailVerifiedAt: &u.At,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation on email
		return domain.User{}, app.ErrEmailTaken
	}
	if err != nil {
		return domain.User{}, err
	}
	return toUser(row), nil
}

func (t *tx) UserByEmail(ctx context.Context, email string) (domain.User, string, error) {
	u, err := t.q.GetUserByEmail(ctx, email)
	if err != nil {
		return domain.User{}, "", notFound(err)
	}
	return toUser(u), u.PasswordHash, nil
}

func (t *tx) UserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	u, err := t.q.GetUserByID(ctx, id)
	if err != nil {
		return domain.User{}, notFound(err)
	}
	return toUser(u), nil
}

func (t *tx) MarkEmailVerified(ctx context.Context, id uuid.UUID, at time.Time) error {
	return t.q.MarkEmailVerified(ctx, sqlcdb.MarkEmailVerifiedParams{ID: id, At: at})
}

func (t *tx) SetPassword(ctx context.Context, id uuid.UUID, phc string, at time.Time) error {
	return t.q.UpdatePasswordHash(ctx, sqlcdb.UpdatePasswordHashParams{ID: id, PasswordHash: phc, UpdatedAt: at})
}

func (t *tx) CreateEmailToken(ctx context.Context, userID uuid.UUID, purpose domain.TokenPurpose, hash []byte, createdAt, expiresAt time.Time) error {
	return t.q.CreateEmailToken(ctx, sqlcdb.CreateEmailTokenParams{
		UserID: userID, Purpose: string(purpose), TokenHash: hash, ExpiresAt: expiresAt, CreatedAt: createdAt,
	})
}

func (t *tx) ConsumeEmailToken(ctx context.Context, hash []byte, purpose domain.TokenPurpose, now time.Time) (uuid.UUID, error) {
	id, err := t.q.ConsumeEmailToken(ctx, sqlcdb.ConsumeEmailTokenParams{Now: &now, TokenHash: hash, Purpose: string(purpose)})
	return id, notFound(err)
}

func (t *tx) DeleteOtherSessions(ctx context.Context, userID, keep uuid.UUID) error {
	return t.q.DeleteOtherSessions(ctx, sqlcdb.DeleteOtherSessionsParams{UserID: userID, ID: keep})
}

func (t *tx) UpdateProfile(ctx context.Context, id uuid.UUID, first, last string, setPhone bool, phone string, at time.Time) (domain.User, error) {
	u, err := t.q.UpdateProfile(ctx, sqlcdb.UpdateProfileParams{FirstName: first, LastName: last, SetPhone: setPhone, Phone: strPtr(phone), At: at, ID: id})
	if err != nil {
		return domain.User{}, notFound(err)
	}
	return toUser(u), nil
}

func (t *tx) CreateSession(ctx context.Context, s app.Session) (uuid.UUID, error) {
	return t.q.CreateSession(ctx, sqlcdb.CreateSessionParams{
		UserID: s.UserID, TokenHash: s.TokenHash, Role: string(s.Role), CreatedAt: s.CreatedAt,
		ExpiresAt: s.ExpiresAt, Ip: strPtr(s.IP), UserAgent: strPtr(s.UserAgent),
	})
}

func (t *tx) SessionByTokenHash(ctx context.Context, hash []byte) (app.Session, domain.User, error) {
	row, err := t.q.GetSessionByTokenHash(ctx, hash)
	if err != nil {
		return app.Session{}, domain.User{}, notFound(err)
	}
	s := row.Session
	return app.Session{
		ID: s.ID, UserID: s.UserID, TokenHash: s.TokenHash, Role: domain.Role(s.Role), CreatedAt: s.CreatedAt,
		LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt, IP: deref(s.Ip), UserAgent: deref(s.UserAgent),
	}, toUser(row.User), nil
}

func (t *tx) TouchSession(ctx context.Context, id uuid.UUID, at time.Time) error {
	return t.q.TouchSession(ctx, sqlcdb.TouchSessionParams{ID: id, LastSeenAt: at})
}

func (t *tx) DeleteSession(ctx context.Context, id uuid.UUID) error {
	return t.q.DeleteSession(ctx, id)
}

func (t *tx) LockMoney(ctx context.Context, userID uuid.UUID) error {
	db, ok := t.db.(ledgerpg.DBTX) // a pgx.Tx inside InTx
	if !ok {
		return errors.New("identity: LockMoney needs a transaction")
	}
	_, err := ledgerpg.LockOwnedAccount(ctx, db, ledger.KindSalary, userID)
	return err
}

func (t *tx) CloseUser(ctx context.Context, id uuid.UUID, at time.Time) error {
	return t.q.CloseUser(ctx, sqlcdb.CloseUserParams{ID: id, At: &at})
}

func (t *tx) DeleteUserSessions(ctx context.Context, userID uuid.UUID) error {
	return t.q.DeleteUserSessions(ctx, userID)
}

func (t *tx) CountRateEvents(ctx context.Context, action, key string, since time.Time) (int, error) {
	n, err := t.q.CountRateEvents(ctx, sqlcdb.CountRateEventsParams{Action: action, Key: key, Since: since})
	return int(n), err
}

func (t *tx) OldestRateEventSince(ctx context.Context, action, key string, since time.Time) (time.Time, error) {
	at, err := t.q.OldestRateEventSince(ctx, sqlcdb.OldestRateEventSinceParams{Action: action, Key: key, Since: since})
	return at, notFound(err)
}

func (t *tx) RecordRateEvent(ctx context.Context, action, key string, at time.Time) error {
	return t.q.InsertRateEvent(ctx, sqlcdb.InsertRateEventParams{Action: action, Key: key, CreatedAt: at})
}

func (t *tx) LockRateKey(ctx context.Context, action, key string) error {
	return t.q.LockRateKey(ctx, sqlcdb.LockRateKeyParams{Action: action, Key: key})
}

func (t *tx) ReserveRateEvent(ctx context.Context, action, key string, at time.Time) (int64, error) {
	return t.q.ReserveRateEvent(ctx, sqlcdb.ReserveRateEventParams{Action: action, Key: key, CreatedAt: at})
}

func (t *tx) DeleteRateEvents(ctx context.Context, ids []int64) error {
	return t.q.DeleteRateEvents(ctx, ids)
}

func (t *tx) ConsumeUserTokens(ctx context.Context, userID uuid.UUID, purpose domain.TokenPurpose, now time.Time) error {
	return t.q.ConsumeUserTokens(ctx, sqlcdb.ConsumeUserTokensParams{Now: &now, UserID: userID, Purpose: string(purpose)})
}

func (t *tx) Audit(ctx context.Context, e app.AuditEvent) error {
	md := e.Metadata
	if md == nil {
		md = map[string]any{}
	}
	b, err := json.Marshal(md)
	if err != nil {
		return err
	}
	return t.q.InsertAuditEvent(ctx, sqlcdb.InsertAuditEventParams{
		ActorUserID: e.ActorUserID, ActorRole: strPtr(e.ActorRole), Action: e.Action,
		TargetType: strPtr(e.TargetType), TargetID: strPtr(e.TargetID),
		Ip: strPtr(e.Meta.IP), UserAgent: strPtr(e.Meta.UserAgent), Metadata: b, CreatedAt: e.At,
	})
}

func (t *tx) EnqueueEmail(ctx context.Context, job app.EmailJob) error {
	return jobs.Enqueue(ctx, t.db, "email.send", job)
}
