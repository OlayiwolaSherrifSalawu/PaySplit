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
