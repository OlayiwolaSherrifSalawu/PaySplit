// Package postgres is the notifications store: in-app notices,
// preferences, and the delivery jobs queued with them.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/postgres/notificationsdb"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs"
)

type Store struct {
	*tx
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{tx: &tx{q: notificationsdb.New(pool), db: pool}, pool: pool}
}

func (s *Store) InTx(ctx context.Context, fn func(app.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(t pgx.Tx) error {
		return fn(&tx{q: notificationsdb.New(t), db: t})
	})
}

func (s *Store) SetPreference(ctx context.Context, userID uuid.UUID, event, channel string, enabled bool, at time.Time) error {
	return s.q.SetPreference(ctx, notificationsdb.SetPreferenceParams{UserID: userID, Event: event, Channel: channel, Enabled: enabled, UpdatedAt: at})
}

type tx struct {
	q  *notificationsdb.Queries
	db jobs.DBTX
}

func (t *tx) InsertNotification(ctx context.Context, n app.Notification) (bool, error) {
	_, err := t.q.InsertNotification(ctx, notificationsdb.InsertNotificationParams{UserID: n.UserID, Event: n.Event, Key: n.Key,
		Title: n.Title, Body: n.Body, CreatedAt: n.At})
	if errors.Is(err, pgx.ErrNoRows) { // ON CONFLICT DO NOTHING: already notified
		return false, nil
	}
	return err == nil, err
}

func (t *tx) Preferences(ctx context.Context, userID uuid.UUID) (map[string]map[string]bool, error) {
	rows, err := t.q.Preferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for _, r := range rows {
		if out[r.Event] == nil {
			out[r.Event] = map[string]bool{}
		}
		out[r.Event][r.Channel] = r.Enabled
	}
	return out, nil
}

func (t *tx) Enqueue(ctx context.Context, kind string, payload any) error {
	return jobs.Enqueue(ctx, t.db, kind, payload)
}

func (s *Store) EnsureMonthlyJob(ctx context.Context, now time.Time) error {
	return EnsureMonthlyJob(ctx, s.pool, now)
}

// EnsureMonthlyJob books the next monthly summaries run unless one is
// already booked for later (main calls it at startup; the job calls it when
// it finishes). One statement, so two instances starting together can't
// both book it. The run in progress (run_at in the past) doesn't count.
func EnsureMonthlyJob(ctx context.Context, db jobs.DBTX, now time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO jobs (kind, payload, run_at)
		SELECT $1::text, '{}'::jsonb, $2
		WHERE NOT EXISTS (SELECT 1 FROM jobs WHERE kind = $1::text AND status = 'pending' AND run_at > $3)`,
		app.KindMonthlySummaries, app.NextMonthlyRun(now), now)
	return err
}

func (s *Store) Inbox(ctx context.Context, userID uuid.UUID) ([]app.NotificationView, int, error) {
	rows, err := s.q.Inbox(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	unread, err := s.q.UnreadCount(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	out := make([]app.NotificationView, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.NotificationView{ID: r.ID, Event: r.Event, Title: r.Title, Body: r.Body, ReadAt: r.ReadAt, CreatedAt: r.CreatedAt})
	}
	return out, int(unread), nil
}

func (s *Store) MarkAllRead(ctx context.Context, userID uuid.UUID, at time.Time) error {
	return s.q.MarkAllRead(ctx, notificationsdb.MarkAllReadParams{UserID: userID, ReadAt: &at})
}

func (s *Store) PushSubscriptions(ctx context.Context, userID uuid.UUID) ([]app.PushSubscription, error) {
	rows, err := s.q.PushSubscriptions(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]app.PushSubscription, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.PushSubscription{Endpoint: r.Endpoint, P256dh: r.P256dh, Auth: r.Auth})
	}
	return out, nil
}

func (s *Store) UpsertPushSubscription(ctx context.Context, userID uuid.UUID, sub app.PushSubscription) error {
	return s.q.UpsertPushSubscription(ctx, notificationsdb.UpsertPushSubscriptionParams{UserID: userID, Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth})
}

func (s *Store) DeletePushSubscription(ctx context.Context, endpoint string) error {
	return s.q.DeletePushSubscription(ctx, endpoint)
}

func (s *Store) DeleteUserPushSubscription(ctx context.Context, userID uuid.UUID, endpoint string) error {
	return s.q.DeleteUserPushSubscription(ctx, notificationsdb.DeleteUserPushSubscriptionParams{UserID: userID, Endpoint: endpoint})
}

func (s *Store) Phone(ctx context.Context, userID uuid.UUID) (string, error) {
	return s.q.Phone(ctx, userID)
}
