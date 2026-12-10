package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database/dbtest"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs/jobsdb"
)

// Tests share one database, so each test uses its own job kind and a worker
// only ever claims kinds it has handlers for.
func uniqueKind(t *testing.T) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "test." + t.Name() + "." + hex.EncodeToString(b)
}

type jobRow struct {
	status    string
	attempts  int
	runAt     time.Time
	lastError *string
}

func jobsOfKind(t *testing.T, pool *pgxpool.Pool, kind string) []jobRow {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT status, attempts, run_at, last_error FROM jobs WHERE kind = $1 ORDER BY id`, kind)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (jobRow, error) {
		var j jobRow
		return j, r.Scan(&j.status, &j.attempts, &j.runAt, &j.lastError)
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func newWorker(pool *pgxpool.Pool, kind string, h Handler, now time.Time) *Worker {
	return &Worker{Pool: pool, Handlers: map[string]Handler{kind: h}, Now: func() time.Time { return now }}
}

func TestEnqueueRollsBackWithTx(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := Enqueue(ctx, tx, kind, map[string]string{"to": "a@x.com"}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)

	if got := jobsOfKind(t, pool, kind); len(got) != 0 {
		t.Fatalf("jobs after rollback = %d, want 0 (the job must share the caller's transaction)", len(got))
	}
}

func TestRunOnceSuccessDeletes(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)
	_ = Enqueue(ctx, pool, kind, map[string]string{"hello": "world"})

	var got map[string]string
	w := newWorker(pool, kind, func(_ context.Context, p json.RawMessage) error {
		return json.Unmarshal(p, &got)
	}, time.Now())

	ran, err := w.RunOnce(ctx)
	if err != nil || !ran {
		t.Fatalf("RunOnce = %v, %v; want true, nil", ran, err)
	}
	if got["hello"] != "world" {
		t.Fatalf("handler payload = %v", got)
	}
	if n := len(jobsOfKind(t, pool, kind)); n != 0 {
		t.Fatalf("jobs left = %d, want 0", n)
	}
}

func TestRunOnceFailureSchedulesRetry(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)
	_ = Enqueue(ctx, pool, kind, struct{}{})
	now := time.Now().Add(time.Minute) // after the job's run_at
	w := newWorker(pool, kind, func(context.Context, json.RawMessage) error {
		return errors.New("brevo: 503")
	}, now)

	if ran, err := w.RunOnce(ctx); err != nil || !ran {
		t.Fatalf("RunOnce = %v, %v", ran, err)
	}
	j := jobsOfKind(t, pool, kind)
	if len(j) != 1 || j[0].status != "pending" || j[0].attempts != 1 {
		t.Fatalf("job = %+v, want 1 pending job with attempts=1", j)
	}
	if d := j[0].runAt.Sub(now); d < 1900*time.Millisecond || d > 2100*time.Millisecond {
		t.Fatalf("run_at = now+%v, want now+2s", d)
	}
	if j[0].lastError == nil || *j[0].lastError != "brevo: 503" {
		t.Fatalf("last_error = %v", j[0].lastError)
	}
	// Not due yet: a second RunOnce at the same instant finds nothing.
	if ran, _ := w.RunOnce(ctx); ran {
		t.Fatal("job ran again before its retry time")
	}
}

func TestRunOnceKillsAfterMaxAttempts(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)
	_ = Enqueue(ctx, pool, kind, struct{}{})
	fail := func(context.Context, json.RawMessage) error { return errors.New("always fails") }

	now := time.Now()
	for i := 0; i < 8; i++ {
		now = now.Add(2 * time.Hour) // past any backoff
		if ran, err := newWorker(pool, kind, fail, now).RunOnce(ctx); err != nil || !ran {
			t.Fatalf("attempt %d: RunOnce = %v, %v", i+1, ran, err)
		}
	}
	j := jobsOfKind(t, pool, kind)
	if len(j) != 1 || j[0].status != "dead" || j[0].attempts != 8 {
		t.Fatalf("job = %+v, want dead after 8 attempts", j)
	}
	if ran, _ := newWorker(pool, kind, fail, now.Add(2*time.Hour)).RunOnce(ctx); ran {
		t.Fatal("a dead job was claimed again")
	}
}

func TestWorkerIgnoresKindsItCannotHandle(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	foreign := uniqueKind(t)
	_ = Enqueue(ctx, pool, foreign, struct{}{})

	w := newWorker(pool, uniqueKind(t), func(context.Context, json.RawMessage) error { return nil }, time.Now().Add(time.Minute))
	if ran, err := w.RunOnce(ctx); err != nil || ran {
		t.Fatalf("RunOnce = %v, %v; want false, nil", ran, err)
	}
	if j := jobsOfKind(t, pool, foreign); len(j) != 1 || j[0].status != "pending" {
		t.Fatalf("foreign job = %+v, want untouched and pending", j)
	}
}

func TestClaimSkipsLocked(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)
	_ = Enqueue(ctx, pool, kind, struct{}{})
	_ = Enqueue(ctx, pool, kind, struct{}{})
	now := time.Now().Add(time.Minute)

	tx1, _ := pool.Begin(ctx)
	defer tx1.Rollback(ctx)
	tx2, _ := pool.Begin(ctx)
	defer tx2.Rollback(ctx)

	args := jobsdb.ClaimJobParams{Now: now, Kinds: []string{kind}}
	j1, err := jobsdb.New(tx1).ClaimJob(ctx, args)
	if err != nil {
		t.Fatal(err)
	}
	// tx1 still holds its row lock; tx2 must skip that row, not wait for it.
	j2, err := jobsdb.New(tx2).ClaimJob(ctx, args)
	if err != nil {
		t.Fatal(err)
	}
	if j1.ID == j2.ID {
		t.Fatalf("both transactions claimed job %d", j1.ID)
	}
}

func TestBackoff(t *testing.T) {
	for attempt, want := range map[int]time.Duration{
		1: 2 * time.Second, 2: 4 * time.Second, 10: 1024 * time.Second,
		12: time.Hour, 13: time.Hour, 100: time.Hour,
	} {
		if got := Backoff(attempt); got != want {
			t.Errorf("Backoff(%d) = %v, want %v", attempt, got, want)
		}
	}
}

func TestEnqueueAtWaitsUntilDue(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)
	ran := 0
	now := time.Now()
	w := &Worker{Pool: pool, Handlers: map[string]Handler{kind: func(context.Context, json.RawMessage) error { ran++; return nil }},
		Now: func() time.Time { return now }}
	if err := EnqueueAt(ctx, pool, kind, map[string]string{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.RunOnce(ctx); got || ran != 0 {
		t.Fatal("a job due in a minute ran now")
	}
	now = now.Add(2 * time.Minute)
	if got, _ := w.RunOnce(ctx); !got || ran != 1 {
		t.Fatal("the job didn't run once due")
	}
}

// A panicking handler must not take the server down: the panic becomes an
// ordinary failure, so the job is retried and eventually dies.
func TestRunOncePanicBecomesRetry(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)
	_ = Enqueue(ctx, pool, kind, struct{}{})
	w := newWorker(pool, kind, func(context.Context, json.RawMessage) error {
		var m map[string]int
		m["boom"] = 1 // nil map write panics
		return nil
	}, time.Now().Add(time.Minute))

	if ran, err := w.RunOnce(ctx); err != nil || !ran {
		t.Fatalf("RunOnce = %v, %v", ran, err)
	}
	j := jobsOfKind(t, pool, kind)
	if len(j) != 1 || j[0].status != "pending" || j[0].attempts != 1 {
		t.Fatalf("job = %+v, want 1 pending job with attempts=1", j)
	}
	if j[0].lastError == nil || !strings.HasPrefix(*j[0].lastError, "panic: ") {
		t.Fatalf("last_error = %v, want a panic message", j[0].lastError)
	}
}

// When a job runs out of attempts, its kind's OnDead hook runs in the same
// transaction, so the owner can follow up (e.g. check a transfer's status).
func TestRunOnceCallsOnDeadWhenKilled(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	kind := uniqueKind(t)
	_ = Enqueue(ctx, pool, kind, map[string]string{"id": "t1"})
	fail := func(context.Context, json.RawMessage) error { return errors.New("down") }
	var got []string
	now := time.Now()
	for i := 0; i < 8; i++ {
		now = now.Add(2 * time.Hour)
		w := newWorker(pool, kind, fail, now)
		w.OnDead = map[string]DeadHandler{kind: func(_ context.Context, _ pgx.Tx, payload json.RawMessage) error {
			got = append(got, string(payload))
			return nil
		}}
		if _, err := w.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 1 || got[0] != `{"id": "t1"}` {
		t.Fatalf("OnDead calls = %q, want one with the payload", got)
	}
}
