package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs/jobsdb"
)

// Handler runs one job. Returning an error schedules a retry.
type Handler func(ctx context.Context, payload json.RawMessage) error

// DeadHandler runs, in the worker's transaction, when a job of its kind
// runs out of attempts, so its owner can follow up instead of leaving the
// work silently undone.
type DeadHandler func(ctx context.Context, tx pgx.Tx, payload json.RawMessage) error

const (
	handlerTimeout = 30 * time.Second
	maxErrorLen    = 500
)

type Worker struct {
	Pool      *pgxpool.Pool
	Handlers  map[string]Handler
	OnDead    map[string]DeadHandler // optional, per kind
	Logger    *slog.Logger
	PollEvery time.Duration    // idle wait between polls; default 2s
	Now       func() time.Time // injectable clock; default time.Now
}

// RunOnce claims and runs at most one due job. ran is false when there was
// nothing to do.
//
// The handler runs while this transaction holds the job's row lock. If the
// process dies mid-job, Postgres rolls the transaction back and the job is
// simply pending again: delivery is AT-LEAST-ONCE, so handlers must cope
// with running twice.
func (w *Worker) RunOnce(ctx context.Context) (ran bool, err error) {
	now := w.now()
	err = pgx.BeginFunc(ctx, w.Pool, func(tx pgx.Tx) error {
		q := jobsdb.New(tx)
		job, err := q.ClaimJob(ctx, jobsdb.ClaimJobParams{Now: now, Kinds: slices.Collect(maps.Keys(w.Handlers))})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("jobs: claim: %w", err)
		}
		ran = true

		hctx, cancel := context.WithTimeout(ctx, handlerTimeout)
		herr := safeRun(hctx, w.Handlers[job.Kind], job.Payload)
		cancel()
		if herr == nil {
			return q.DeleteJob(ctx, job.ID)
		}

		attempts := job.Attempts + 1
		msg := herr.Error()
		if len(msg) > maxErrorLen {
			msg = msg[:maxErrorLen]
		}
		w.logger().Warn("job failed", "kind", job.Kind, "id", job.ID, "attempt", attempts, "err", msg)
		if attempts >= job.MaxAttempts {
			w.logger().Error("job dead", "kind", job.Kind, "id", job.ID, "attempts", attempts, "err", msg)
			if dead := w.OnDead[job.Kind]; dead != nil {
				if err := dead(ctx, tx, job.Payload); err != nil {
					return fmt.Errorf("jobs: on dead %s: %w", job.Kind, err)
				}
			}
			return q.KillJob(ctx, jobsdb.KillJobParams{ID: job.ID, Attempts: attempts, LastError: &msg})
		}
		return q.RetryJob(ctx, jobsdb.RetryJobParams{
			ID: job.ID, Attempts: attempts, RunAt: now.Add(Backoff(int(attempts))), LastError: &msg,
		})
	})
	return ran, err
}

// safeRun calls h and turns a panic into an error, so one bad job is
// retried and eventually dies instead of crashing the whole server (and
// crash-looping, as the job would still be pending after a restart).
func safeRun(ctx context.Context, h Handler, payload json.RawMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return h(ctx, payload)
}

// Run processes jobs until ctx is cancelled (graceful shutdown).
func (w *Worker) Run(ctx context.Context) {
	poll := w.PollEvery
	if poll == 0 {
		poll = 2 * time.Second
	}
	for ctx.Err() == nil {
		ran, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.logger().Error("job worker", "err", err)
		}
		if ran && err == nil {
			continue // more work may be waiting
		}
		select {
		case <-ctx.Done():
		case <-time.After(poll):
		}
	}
}

func (w *Worker) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

func (w *Worker) logger() *slog.Logger {
	if w.Logger != nil {
		return w.Logger
	}
	return slog.Default()
}
