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
