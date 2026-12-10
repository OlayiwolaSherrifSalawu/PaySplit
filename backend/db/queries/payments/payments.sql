-- name: GetSalaryDay :one
SELECT day FROM salary_schedules WHERE user_id = $1;

-- name: UpsertSalaryDay :exec
INSERT INTO salary_schedules (user_id, day, updated_at) VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE SET day = EXCLUDED.day, updated_at = EXCLUDED.updated_at;

-- name: GetVirtualAccount :one
SELECT * FROM virtual_accounts WHERE user_id = $1;

-- name: GetVirtualAccountByRef :one
-- The customer's name and email come along for the "salary received" email.
SELECT va.*, u.first_name, u.email
FROM virtual_accounts va JOIN users u ON u.id = va.user_id
WHERE va.account_reference = $1;

-- name: InsertVirtualAccount :exec
INSERT INTO virtual_accounts (user_id, provider, account_reference, bank_name, bank_code, account_number, account_name, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id) DO NOTHING;

-- name: InsertSalaryPayment :one
INSERT INTO salary_payments (user_id, provider, provider_reference, amount_kobo, paid_at, entry_id)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id;

-- name: RecentSalaryPayments :many
SELECT provider_reference, amount_kobo, paid_at FROM salary_payments
WHERE user_id = $1 ORDER BY paid_at DESC, created_at DESC LIMIT $2;

-- name: GetTransfer :one
SELECT t.id, t.user_id, t.reference, t.amount_kobo, t.bank_code, t.bank_name, t.account_number, t.account_name,
       t.status, t.created_at, t.narration, u.first_name, u.email
FROM transfers t JOIN users u ON u.id = t.user_id WHERE t.id = $1;

-- name: LockTransferByReference :one
SELECT t.id, t.user_id, t.reference, t.amount_kobo, t.bank_code, t.bank_name, t.account_number, t.account_name,
       t.status, t.created_at, t.narration, u.first_name, u.email
FROM transfers t JOIN users u ON u.id = t.user_id WHERE t.reference = $1 FOR UPDATE OF t;

-- name: SetTransferStatus :exec
UPDATE transfers SET status = $2, failure_reason = $3,
       provider_reference = CASE WHEN sqlc.arg(provider_reference)::text = '' THEN provider_reference ELSE sqlc.arg(provider_reference)::text END,
       updated_at = now()
WHERE id = $1;

-- name: RecordAttempt :exec
-- Counted before the provider is called, in its own transaction, so an
-- attempt that crashes mid-call still counts.
UPDATE transfers SET attempts = attempts + 1, last_attempt_at = $2, updated_at = now() WHERE id = $1;

-- name: RecordAttemptError :exec
UPDATE transfers SET last_error = $2, updated_at = now() WHERE id = $1;

-- name: InsertPayIn :one
INSERT INTO admin_pay_ins (admin_id, user_id, amount_kobo, reference, outcome) VALUES ($1, $2, $3, $4, $5) RETURNING id;

-- name: UserClosed :one
-- Read after taking the salary account lock, so a close that committed
-- first is always seen (FR-25).
SELECT (closed_at IS NOT NULL)::boolean AS closed FROM users WHERE id = $1;
