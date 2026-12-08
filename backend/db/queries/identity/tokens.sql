-- name: CreateEmailToken :exec
INSERT INTO email_tokens (user_id, purpose, token_hash, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: ConsumeEmailToken :one
-- One atomic statement: of two simultaneous clicks, exactly one gets a row.
UPDATE email_tokens
SET consumed_at = sqlc.arg(now)
WHERE token_hash = sqlc.arg(token_hash)
  AND purpose = sqlc.arg(purpose)
  AND consumed_at IS NULL
  AND expires_at > sqlc.arg(now)
RETURNING user_id;

-- name: ConsumeUserTokens :exec
-- Voids every other outstanding link of this purpose (after a reset, older
-- reset emails must stop working).
UPDATE email_tokens SET consumed_at = sqlc.arg(now)
WHERE user_id = sqlc.arg(user_id) AND purpose = sqlc.arg(purpose) AND consumed_at IS NULL;
