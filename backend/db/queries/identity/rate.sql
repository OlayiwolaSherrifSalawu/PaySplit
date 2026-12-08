-- name: CountRateEvents :one
SELECT count(*) FROM rate_events
WHERE action = $1 AND key = $2 AND created_at > sqlc.arg(since);

-- name: OldestRateEventSince :one
SELECT created_at FROM rate_events
WHERE action = $1 AND key = $2 AND created_at > sqlc.arg(since)
ORDER BY created_at
LIMIT 1;

-- name: InsertRateEvent :exec
INSERT INTO rate_events (action, key, created_at) VALUES ($1, $2, $3);

-- name: LockRateKey :exec
-- Serialises check-then-record for one (action, key) until the transaction
-- ends, so a burst of simultaneous requests can't all see "under the limit".
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(action)::text || '|' || sqlc.arg(key)::text, 0));

-- name: ReserveRateEvent :one
INSERT INTO rate_events (action, key, created_at) VALUES ($1, $2, $3) RETURNING id;

-- name: DeleteRateEvents :exec
DELETE FROM rate_events WHERE id = ANY(sqlc.arg(ids)::bigint[]);
