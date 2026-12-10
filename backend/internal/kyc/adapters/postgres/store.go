// Package postgres implements the KYC app's Store port with the sqlc queries.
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

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/postgres/kycdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs"
)

type Store struct {
	*tx
	pool *pgxpool.Pool
}

var _ app.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{tx: &tx{q: kycdb.New(pool), db: pool}, pool: pool}
}

func (s *Store) InTx(ctx context.Context, fn func(app.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(t pgx.Tx) error {
		return fn(&tx{q: kycdb.New(t), db: t})
	})
}

type tx struct {
	q  *kycdb.Queries
	db jobs.DBTX
}

func (t *tx) GetCase(ctx context.Context, userID uuid.UUID) (domain.Case, error) {
	row, err := t.q.GetCase(ctx, userID)
	return toCase(row), notFound(err)
}

func (t *tx) GetCaseForUpdate(ctx context.Context, userID uuid.UUID) (domain.Case, error) {
	row, err := t.q.GetCaseForUpdate(ctx, userID)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "55P03" { // lock_not_available
		return domain.Case{}, app.ErrVerificationInProgress
	}
	return toCase(row), notFound(err)
}

func (t *tx) SaveCase(ctx context.Context, c domain.Case, now time.Time) error {
	err := t.q.UpsertCase(ctx, kycdb.UpsertCaseParams{
		UserID: c.UserID, Country: strPtr(c.Country), Phone: strPtr(c.Phone), Status: string(c.Status),
		IDType: strPtr(string(c.IDType)), IDLast4: strPtr(c.IDLast4),
		IdentityPassedAt: c.IdentityPassedAt, SelfiePassedAt: c.SelfiePassedAt, ApprovedAt: c.ApprovedAt,
		IdentityAttempts: int32(c.IdentityAttempts), SelfieAttempts: int32(c.SelfieAttempts),
		LastFailure: c.LastFailure, CreatedAt: now, IDFingerprint: c.IDFingerprint,
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" && pgErr.ConstraintName == "kyc_cases_id_fingerprint_key" {
		return app.ErrIDInUse
	}
	return err
}

func (t *tx) FingerprintInUse(ctx context.Context, fp []byte, except uuid.UUID) (bool, error) {
	return t.q.FingerprintInUse(ctx, kycdb.FingerprintInUseParams{IDFingerprint: fp, UserID: except})
}

func (t *tx) CountChecksSince(ctx context.Context, userID uuid.UUID, since time.Time) (int, error) {
	n, err := t.q.CountChecksSince(ctx, kycdb.CountChecksSinceParams{UserID: userID, CreatedAt: since})
	return int(n), err
}

func (t *tx) RecordCheck(ctx context.Context, c app.Check) error {
	scores := c.Scores
	if scores == nil {
		scores = map[string]float64{}
	}
	b, err := json.Marshal(scores)
	if err != nil {
		return err
	}
	return t.q.InsertCheck(ctx, kycdb.InsertCheckParams{
		UserID: c.UserID, Kind: c.Kind, IDType: string(c.IDType), Outcome: c.Outcome, Reason: c.Reason, Scores: b, CreatedAt: c.At,
	})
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
	actor, role := e.UserID, "customer"
	if e.AdminID != uuid.Nil {
		actor, role = e.AdminID, "admin"
	}
	return t.q.InsertAudit(ctx, kycdb.InsertAuditParams{
		ActorUserID: &actor, ActorRole: &role, Action: e.Action,
		TargetType: strPtr("user"), TargetID: strPtr(e.UserID.String()),
		Ip: strPtr(e.Meta.IP), UserAgent: strPtr(e.Meta.UserAgent), Metadata: b, CreatedAt: e.At,
	})
}

func (t *tx) Contact(ctx context.Context, userID uuid.UUID) (string, string, error) {
	c, err := t.q.Contact(ctx, userID)
	return c.FirstName, c.Email, notFound(err)
}

func (t *tx) Enqueue(ctx context.Context, kind string, payload any) error {
	return jobs.Enqueue(ctx, t.db, kind, payload)
}

func toCase(r kycdb.KycCase) domain.Case {
	return domain.Case{
		UserID: r.UserID, Country: deref(r.Country), Phone: deref(r.Phone), Status: domain.Status(r.Status),
		IDType: domain.IDType(deref(r.IDType)), IDLast4: deref(r.IDLast4),
		IdentityPassedAt: r.IdentityPassedAt, SelfiePassedAt: r.SelfiePassedAt, ApprovedAt: r.ApprovedAt,
		IdentityAttempts: int(r.IdentityAttempts), SelfieAttempts: int(r.SelfieAttempts), LastFailure: r.LastFailure,
		IDFingerprint: r.IDFingerprint,
	}
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNotFound
	}
	return err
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
