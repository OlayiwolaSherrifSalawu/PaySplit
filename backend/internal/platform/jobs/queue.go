// Package jobs is a small job queue stored in Postgres.
//
// Producers call Enqueue with their OWN open transaction, so the job commits
// or rolls back together with the data it belongs to (the "transactional
// outbox"): a user row can never exist without its verification email job.
// A Worker claims due jobs with FOR UPDATE SKIP LOCKED and runs them.
package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs/jobsdb"
)

// DBTX is satisfied by *pgxpool.Pool and pgx.Tx.
type DBTX = jobsdb.DBTX

// Enqueue stores a job to run as soon as a worker is free.
func Enqueue(ctx context.Context, db DBTX, kind string, payload any) error {
	return EnqueueAt(ctx, db, kind, payload, time.Now())
}

// EnqueueAt stores a job that no worker claims before runAt (e.g. "check
// this transfer's status again in a minute").
func EnqueueAt(ctx context.Context, db DBTX, kind string, payload any, runAt time.Time) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("jobs: marshal %s payload: %w", kind, err)
	}
	return jobsdb.New(db).EnqueueJob(ctx, jobsdb.EnqueueJobParams{Kind: kind, Payload: b, RunAt: runAt})
}

// Backoff is the wait before retry number `attempt`: 2s, 4s, 8s, ...
// doubling up to one hour. Spacing retries out stops us hammering a
// provider that is already struggling.
func Backoff(attempt int) time.Duration {
	if attempt >= 12 { // 2^12 s > 1h; also avoids overflow for big values
		return time.Hour
	}
	return min(time.Duration(1<<attempt)*time.Second, time.Hour)
}

// UserJobDead says whether a customer's job of this kind ran out of tries
// and nothing is queued to replace it.
func UserJobDead(ctx context.Context, db DBTX, kind string, userID string) (bool, error) {
	return jobsdb.New(db).UserJobDead(ctx, jobsdb.UserJobDeadParams{Kind: kind, UserID: userID})
}

// ReviveUserJob queues a customer's dead job again, with fresh tries. It
// does nothing when no such job is dead.
func ReviveUserJob(ctx context.Context, db DBTX, kind string, userID string) error {
	return jobsdb.New(db).ReviveUserJob(ctx, jobsdb.ReviveUserJobParams{Kind: kind, UserID: userID, RunAt: time.Now()})
}
