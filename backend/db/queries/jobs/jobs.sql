-- name: EnqueueJob :exec
INSERT INTO jobs (kind, payload, run_at) VALUES ($1, $2, $3);

-- name: ClaimJob :one
-- FOR UPDATE locks the row for this transaction; SKIP LOCKED makes other
-- workers skip it instead of waiting, so no job runs twice at once.
-- A worker only claims kinds it has a handler for, so during a rolling
-- deploy an old instance never grabs a job only the new version can run.
SELECT id, kind, payload, attempts, max_attempts
FROM jobs
WHERE status = 'pending' AND run_at <= sqlc.arg(now) AND kind = ANY(sqlc.arg(kinds)::text[])
ORDER BY run_at
FOR UPDATE SKIP LOCKED
LIMIT 1;

-- name: DeleteJob :exec
DELETE FROM jobs WHERE id = $1;

-- name: RetryJob :exec
UPDATE jobs SET attempts = $2, run_at = $3, last_error = $4 WHERE id = $1;

-- name: KillJob :exec
UPDATE jobs SET status = 'dead', attempts = $2, last_error = $3 WHERE id = $1;
