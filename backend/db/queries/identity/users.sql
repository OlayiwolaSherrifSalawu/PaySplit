-- name: CreateUser :one
-- ON CONFLICT DO NOTHING: a duplicate email returns no row (pgx.ErrNoRows)
-- instead of an error, so concurrent duplicate registrations are safe.
INSERT INTO users (first_name, last_name, email, password_hash, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $5)
ON CONFLICT (email) DO NOTHING
RETURNING *;

-- name: CreateAdmin :one
INSERT INTO users (first_name, last_name, email, password_hash, role, email_verified_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, 'admin', $5, $5, $5)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: MarkEmailVerified :exec
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, sqlc.arg(at)), updated_at = sqlc.arg(at)
WHERE id = sqlc.arg(id);

-- name: UpdatePasswordHash :exec
UPDATE users SET password_hash = $2, updated_at = $3 WHERE id = $1;

-- name: UpdateProfile :one
-- phone NULL keeps the current one (a customer's form never sends it).
UPDATE users
SET first_name = sqlc.arg(first_name), last_name = sqlc.arg(last_name),
    phone = CASE WHEN sqlc.arg(set_phone)::bool THEN sqlc.narg(phone) ELSE phone END,
    updated_at = sqlc.arg(at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: CloseUser :exec
UPDATE users SET closed_at = sqlc.arg(at), updated_at = sqlc.arg(at)
WHERE id = sqlc.arg(id) AND closed_at IS NULL;
