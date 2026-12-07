-- +goose Up
-- A small job queue in Postgres. Producers insert a row in the SAME
-- transaction as their data (transactional outbox); workers claim rows with
-- FOR UPDATE SKIP LOCKED so two workers never run the same job.
CREATE TABLE jobs (
    id           bigserial PRIMARY KEY,
    kind         text NOT NULL,
    payload      jsonb NOT NULL,
    status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'dead')),
    attempts     int NOT NULL DEFAULT 0,
    max_attempts int NOT NULL DEFAULT 8,
    run_at       timestamptz NOT NULL DEFAULT now(),
    last_error   text,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX jobs_pending_idx ON jobs (run_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE jobs;
