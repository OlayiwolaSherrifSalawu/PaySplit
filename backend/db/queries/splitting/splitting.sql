-- name: OwnedWallet :one
SELECT name, (archived_at IS NULL)::bool AS active FROM wallets WHERE id = $1 AND user_id = $2;

-- name: OwnedBeneficiary :one
SELECT (account_name || ' · ' || bank_name)::text AS label, (archived_at IS NULL)::bool AS active
FROM beneficiaries WHERE id = $1 AND user_id = $2;

-- name: InsertRule :one
INSERT INTO split_rules (user_id, wallet_id, beneficiary_id, amount_kind, amount_kobo, percent_bps, priority, name)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id;

-- name: ListRules :many
-- Destination labels and state come from the destinations tables.
SELECT r.id, r.wallet_id, r.beneficiary_id, r.amount_kind, r.amount_kobo, r.percent_bps, r.priority, r.status, r.created_at, r.name,
       COALESCE(w.name, b.account_name || ' · ' || b.bank_name)::text AS label,
       COALESCE(w.category, b.category, 'other')::text AS destination_category,
       (COALESCE(w.archived_at, b.archived_at) IS NULL)::bool AS destination_active,
       COALESCE(b.bank_code, '')::text AS bank_code, COALESCE(b.bank_name, '')::text AS bank_name,
       COALESCE(b.account_number, '')::text AS account_number, COALESCE(b.account_name, '')::text AS account_name,
       COALESCE(b.narration, '')::text AS narration
FROM split_rules r
LEFT JOIN wallets w ON w.id = r.wallet_id
LEFT JOIN beneficiaries b ON b.id = r.beneficiary_id
WHERE r.user_id = sqlc.arg(user_id) AND r.deleted_at IS NULL
  AND (NOT sqlc.arg(active_only)::bool OR r.status = 'active')
  AND (sqlc.narg(rule_id)::uuid IS NULL OR r.id = sqlc.narg(rule_id))
ORDER BY r.priority, r.created_at, r.id;

-- name: LockRule :one
SELECT id FROM split_rules WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL FOR UPDATE;

-- name: UpdateRuleAmount :exec
UPDATE split_rules SET amount_kind = $3, amount_kobo = $4, percent_bps = $5, priority = $6, name = $7, updated_at = now()
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- name: SetRuleStatus :exec
UPDATE split_rules SET status = $3, updated_at = now() WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- name: DeleteRule :execrows
UPDATE split_rules SET deleted_at = now(), status = 'paused' WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- name: InsertExecution :one
-- An automatic run for a salary payment that already has one inserts
-- nothing and returns no row: the job is a no-op.
INSERT INTO split_executions (user_id, trigger, salary_payment_id, base_kobo, available_kobo, allocated_kobo, request_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (salary_payment_id) WHERE trigger = 'auto' DO NOTHING
RETURNING id, created_at;

-- name: ExecutionByRequest :one
-- The run a request ID already made, if any (FR-18 retries).
SELECT id, trigger, base_kobo, available_kobo, allocated_kobo, created_at FROM split_executions
WHERE user_id = $1 AND request_id = $2;

-- name: InsertLine :one
INSERT INTO split_lines (execution_id, position, rule_id, destination_kind, destination_label, requested_kobo, allocated_kobo, outcome, entry_id, priority)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id;

-- name: InsertTransfer :exec
INSERT INTO transfers (id, user_id, split_line_id, reference, amount_kobo, bank_code, bank_name, account_number, account_name, narration)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: RecentExecutions :many
SELECT id, trigger, base_kobo, available_kobo, allocated_kobo, created_at FROM split_executions
WHERE user_id = $1 ORDER BY created_at DESC, id LIMIT $2;

-- name: LinesOf :many
-- priority is the snapshot taken when the split ran (FR-20); lines from
-- before the snapshot existed use the rule's current priority.
SELECT l.execution_id, l.position, l.rule_id, l.destination_kind, l.destination_label, l.requested_kobo, l.allocated_kobo, l.outcome,
       l.entry_id, COALESCE(l.priority, r.priority)::int AS priority, COALESCE(t.status, '')::text AS transfer_status
FROM split_lines l
JOIN split_rules r ON r.id = l.rule_id
LEFT JOIN transfers t ON t.split_line_id = l.id
WHERE l.execution_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY l.execution_id, l.position;

-- name: Contact :one
SELECT first_name, email FROM users WHERE id = $1;

-- name: RuleRuns :many
-- One line per execution of this rule, newest first. available_before is
-- what was left when the rule's turn came: the execution's available amount
-- minus what earlier lines (by position) took. FR-19 shows it on skips.
SELECT e.id AS execution_id, e.created_at, e.trigger, l.requested_kobo, l.allocated_kobo, l.outcome, l.entry_id,
       (e.available_kobo - COALESCE((SELECT SUM(p.allocated_kobo) FROM split_lines p
                                     WHERE p.execution_id = l.execution_id AND p.position < l.position), 0))::bigint AS available_before,
       COALESCE(t.status, '')::text AS transfer_status
FROM split_lines l
JOIN split_executions e ON e.id = l.execution_id
LEFT JOIN transfers t ON t.split_line_id = l.id
WHERE l.rule_id = $1 AND e.user_id = $2
ORDER BY e.created_at DESC, e.id
LIMIT 20;

-- name: UserClosed :one
-- Read under the salary account lock, which closing takes too (FR-25).
SELECT (closed_at IS NOT NULL)::boolean AS closed FROM users WHERE id = $1;

-- name: UnsplitPayments :many
-- Salary payments no run has split yet (FR-18), oldest first.
SELECT sp.id, sp.amount_kobo FROM salary_payments sp
WHERE sp.user_id = $1
  AND NOT EXISTS (SELECT 1 FROM split_execution_payments x WHERE x.salary_payment_id = sp.id)
ORDER BY sp.created_at, sp.id;

-- name: MarkPaymentsSplit :exec
INSERT INTO split_execution_payments (salary_payment_id, execution_id)
SELECT unnest(sqlc.arg(payment_ids)::uuid[]), sqlc.arg(execution_id)::uuid;

-- name: NotVerified :one
-- A customer with a verification that isn't approved (FR-06), such as one
-- asked to verify again. No case at all can't have received a salary.
SELECT EXISTS (SELECT 1 FROM kyc_cases WHERE user_id = $1 AND status <> 'approved')::boolean AS not_verified;
