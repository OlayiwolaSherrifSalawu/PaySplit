-- name: AdminStats :one
-- FR-30: customers only (admins aren't users of the product). Verified is
-- an approved KYC case. Test is the admin's simulated pay-ins (SIM-).
SELECT
    (SELECT count(*) FROM users WHERE role = 'customer')::int AS total_users,
    (SELECT count(*) FROM users u JOIN kyc_cases k ON k.user_id = u.id
     WHERE u.role = 'customer' AND k.status = 'approved')::int AS verified_users,
    -- Pending: started verification and not finished either way.
    (SELECT count(*) FROM users u JOIN kyc_cases k ON k.user_id = u.id
     WHERE u.role = 'customer' AND k.status IN ('in_progress', 'action_required', 'pending_review', 'reverification_required'))::int AS pending_users,
    (SELECT COALESCE(SUM(amount_kobo), 0) FROM salary_payments)::bigint AS salary_paid,
    (SELECT COALESCE(SUM(amount_kobo), 0) FROM salary_payments WHERE provider_reference LIKE 'SIM-%')::bigint AS test_salary_paid;

-- name: AdminUsers :many
-- Newest first, 25 a page. pattern matches email or full name, ignoring
-- case; verified narrows to approved KYC (true) or everyone else (false).
-- paid_this_month is a salary paid in the current Lagos calendar month.
SELECT u.id, (u.first_name || ' ' || u.last_name)::text AS name, u.email::text AS email,
       COALESCE(k.status, 'not_started')::text AS kyc_status, (va.user_id IS NOT NULL)::bool AS has_account,
       (u.closed_at IS NOT NULL)::bool AS closed, u.created_at,
       COALESCE(k.country, '')::text AS country, COALESCE(k.id_type, '')::text AS id_type,
       COALESCE(va.bank_name, '')::text AS bank_name, COALESCE(va.account_number, '')::text AS account_number,
       COALESCE(ss.day, 0)::int AS salary_day,
       COALESCE(pay.total, 0)::bigint AS total_paid, COALESCE(pay.last_amount, 0)::bigint AS last_salary,
       COALESCE(pay.this_month, false)::bool AS paid_this_month
FROM users u
LEFT JOIN kyc_cases k ON k.user_id = u.id
LEFT JOIN virtual_accounts va ON va.user_id = u.id
LEFT JOIN salary_schedules ss ON ss.user_id = u.id
LEFT JOIN LATERAL (
    SELECT SUM(sp.amount_kobo) AS total,
           (array_agg(sp.amount_kobo ORDER BY sp.paid_at DESC, sp.id DESC))[1] AS last_amount,
           bool_or(date_trunc('month', sp.paid_at AT TIME ZONE 'Africa/Lagos') = date_trunc('month', now() AT TIME ZONE 'Africa/Lagos')) AS this_month
    FROM salary_payments sp WHERE sp.user_id = u.id
) pay ON true
WHERE u.role = 'customer'
  AND (sqlc.narg(pattern)::text IS NULL OR u.email::text ILIKE sqlc.narg(pattern) OR (u.first_name || ' ' || u.last_name) ILIKE sqlc.narg(pattern))
  AND (sqlc.narg(verified)::bool IS NULL OR (COALESCE(k.status, '') = 'approved') = sqlc.narg(verified)::bool)
ORDER BY u.created_at DESC, u.id
LIMIT 25 OFFSET @row_offset::int;

-- name: AdminUserCount :one
SELECT count(*)::int FROM users u
LEFT JOIN kyc_cases k ON k.user_id = u.id
WHERE u.role = 'customer'
  AND (sqlc.narg(pattern)::text IS NULL OR u.email::text ILIKE sqlc.narg(pattern) OR (u.first_name || ' ' || u.last_name) ILIKE sqlc.narg(pattern))
  AND (sqlc.narg(verified)::bool IS NULL OR (COALESCE(k.status, '') = 'approved') = sqlc.narg(verified)::bool);

-- name: AdminUser :one
-- One customer's details. The salary account fields are NULL until it is
-- provisioned; the balance is the salary ledger account's postings.
SELECT u.id, (u.first_name || ' ' || u.last_name)::text AS name, u.email::text AS email,
       COALESCE(k.status, 'not_started')::text AS kyc_status, COALESCE(k.phone, '')::text AS phone, u.created_at,
       COALESCE(k.country, '')::text AS country, COALESCE(k.id_type, '')::text AS id_type, COALESCE(k.id_last4, '')::text AS id_last4,
       k.identity_passed_at, k.selfie_passed_at, COALESCE(ss.day, 0)::int AS salary_day,
       (va.user_id IS NOT NULL)::bool AS has_account, (u.closed_at IS NOT NULL)::bool AS closed,
       COALESCE(va.bank_name, '')::text AS bank_name,
       COALESCE(va.account_number, '')::text AS account_number, COALESCE(va.account_name, '')::text AS account_name,
       (SELECT COALESCE(SUM(p.amount), 0) FROM postings p JOIN ledger_accounts la ON la.id = p.account_id
        WHERE la.kind = 'salary' AND la.owner_id = u.id)::bigint AS balance
FROM users u
LEFT JOIN kyc_cases k ON k.user_id = u.id
LEFT JOIN virtual_accounts va ON va.user_id = u.id
LEFT JOIN salary_schedules ss ON ss.user_id = u.id
WHERE u.id = @user_id::uuid AND u.role = 'customer';

-- name: AdminSalaryPayments :many
-- FR-31: every salary payment on the platform, newest first, 25 a page.
-- split_status follows splitting's Status for the payment's automatic
-- split: pending while a transfer is in flight, failed when nothing landed,
-- partial when something was skipped or came back, else successful; and
-- not_split when no automatic split ran for it.
WITH rows AS (
    SELECT sp.id, sp.user_id, (u.first_name || ' ' || u.last_name)::text AS customer, u.email::text AS email,
           sp.amount_kobo, sp.provider_reference, sp.paid_at,
           (CASE
               WHEN x.id IS NULL THEN 'not_split'
               WHEN COALESCE(s.any_pending, false) THEN 'pending'
               WHEN NOT COALESCE(s.landed, false) THEN 'failed'
               WHEN COALESCE(s.missed, false) THEN 'partial'
               ELSE 'successful'
           END)::text AS split_status
    FROM salary_payments sp
    JOIN users u ON u.id = sp.user_id
    LEFT JOIN split_executions x ON x.id = COALESCE(
        (SELECT d.execution_id FROM split_execution_payments d WHERE d.salary_payment_id = sp.id), -- whichever run split it
        (SELECT n.id FROM split_executions n WHERE n.salary_payment_id = sp.id AND n.trigger = 'auto'))
    LEFT JOIN LATERAL (
        SELECT bool_or(t.status = 'pending') AS any_pending,
               bool_or(l.outcome = 'allocated' AND COALESCE(t.status, '') NOT IN ('failed', 'reversed')) AS landed,
               bool_or(l.outcome <> 'allocated' OR t.status IN ('failed', 'reversed')) AS missed
        FROM split_lines l LEFT JOIN transfers t ON t.split_line_id = l.id
        WHERE l.execution_id = x.id
    ) s ON true
    WHERE (sqlc.narg(user_id)::uuid IS NULL OR sp.user_id = sqlc.narg(user_id))
      AND (sqlc.narg(pattern)::text IS NULL OR u.email::text ILIKE sqlc.narg(pattern) OR (u.first_name || ' ' || u.last_name) ILIKE sqlc.narg(pattern))
      AND (sqlc.narg(from_at)::timestamptz IS NULL OR sp.paid_at >= sqlc.narg(from_at))
      AND (sqlc.narg(to_at)::timestamptz IS NULL OR sp.paid_at < sqlc.narg(to_at))
)
SELECT id, user_id, customer, email, amount_kobo, provider_reference, paid_at, split_status, count(*) OVER ()::int AS total
FROM rows
WHERE sqlc.narg(split_status)::text IS NULL OR split_status = sqlc.narg(split_status)
ORDER BY paid_at DESC, id
LIMIT 25 OFFSET @row_offset::int;

-- name: AdminPayIns :many
-- FR-32: the pay-ins admins have sent, newest first. salary_payment_id is
-- set once the provider's confirmation recorded the salary.
SELECT p.id, a.email::text AS admin, p.user_id, (u.first_name || ' ' || u.last_name)::text AS customer,
       p.amount_kobo, p.reference, p.outcome, p.created_at, sp.id AS salary_payment_id
FROM admin_pay_ins p
JOIN users a ON a.id = p.admin_id
JOIN users u ON u.id = p.user_id
LEFT JOIN salary_payments sp ON sp.provider_reference = p.reference
ORDER BY p.created_at DESC, p.id
LIMIT @row_limit::int;

-- name: AdminPayIn :one
-- One pay-in with the split its salary went through, if one ran.
SELECT p.id, a.email::text AS admin, p.user_id, (u.first_name || ' ' || u.last_name)::text AS customer,
       p.amount_kobo, p.reference, p.outcome, p.created_at, sp.id AS salary_payment_id,
       x.id AS execution_id, COALESCE(x.base_kobo, 0)::bigint AS base_kobo,
       COALESCE(x.available_kobo, 0)::bigint AS available_kobo, COALESCE(x.allocated_kobo, 0)::bigint AS allocated_kobo
FROM admin_pay_ins p
JOIN users a ON a.id = p.admin_id
JOIN users u ON u.id = p.user_id
LEFT JOIN salary_payments sp ON sp.provider_reference = p.reference
LEFT JOIN split_executions x ON x.id = COALESCE(
        (SELECT d.execution_id FROM split_execution_payments d WHERE d.salary_payment_id = sp.id), -- whichever run split it
        (SELECT n.id FROM split_executions n WHERE n.salary_payment_id = sp.id AND n.trigger = 'auto'))
WHERE p.id = @id::uuid;

-- name: RunLines :many
-- An execution's lines in the order they ran, with the priority as it was
-- then (or the rule's, for lines from before the snapshot).
SELECT COALESCE(l.priority, r.priority)::int AS priority, l.destination_label, l.requested_kobo, l.allocated_kobo, l.outcome,
       COALESCE(t.status, '')::text AS transfer_status
FROM split_lines l
JOIN split_rules r ON r.id = l.rule_id
LEFT JOIN transfers t ON t.split_line_id = l.id
WHERE l.execution_id = @execution_id::uuid
ORDER BY l.position;
