-- name: MonthlyCustomers :many
-- FR-24: open customer accounts with a salary payment or a split run in
-- [from_at, to_at): who gets a monthly summary.
SELECT u.id, u.first_name, u.email::text AS email
FROM users u
WHERE u.role = 'customer' AND u.closed_at IS NULL
  AND (EXISTS (SELECT 1 FROM salary_payments sp WHERE sp.user_id = u.id AND sp.paid_at >= @from_at::timestamptz AND sp.paid_at < @to_at::timestamptz)
    OR EXISTS (SELECT 1 FROM split_executions x WHERE x.user_id = u.id AND x.created_at >= @from_at::timestamptz AND x.created_at < @to_at::timestamptz))
ORDER BY u.id;

-- name: MonthlyFigures :one
-- One customer's month: salary credited, put in wallets, paid to
-- beneficiaries (transfers the bank confirmed), rules skipped, and runs.
SELECT
    (SELECT COALESCE(SUM(p.amount), 0) FROM postings p
     JOIN ledger_accounts la ON la.id = p.account_id
     JOIN journal_entries je ON je.id = p.entry_id
     WHERE la.kind = 'salary' AND la.owner_id = @user_id::uuid AND je.kind = 'salary_in'
       AND je.created_at >= @from_at::timestamptz AND je.created_at < @to_at::timestamptz)::bigint AS salary_received,
    (SELECT COALESCE(SUM(l.allocated_kobo), 0) FROM split_lines l JOIN split_executions x ON x.id = l.execution_id
     WHERE x.user_id = @user_id::uuid AND l.outcome = 'allocated' AND l.destination_kind = 'wallet'
       AND x.created_at >= @from_at::timestamptz AND x.created_at < @to_at::timestamptz)::bigint AS to_wallets,
    (SELECT COALESCE(SUM(l.allocated_kobo), 0) FROM split_lines l JOIN split_executions x ON x.id = l.execution_id
     JOIN transfers t ON t.split_line_id = l.id
     WHERE x.user_id = @user_id::uuid AND l.outcome = 'allocated' AND t.status = 'success'
       AND x.created_at >= @from_at::timestamptz AND x.created_at < @to_at::timestamptz)::bigint AS to_beneficiaries,
    (SELECT count(*) FROM split_lines l JOIN split_executions x ON x.id = l.execution_id
     WHERE x.user_id = @user_id::uuid AND l.outcome <> 'allocated'
       AND x.created_at >= @from_at::timestamptz AND x.created_at < @to_at::timestamptz)::int AS skipped,
    (SELECT count(*) FROM split_executions x
     WHERE x.user_id = @user_id::uuid AND x.created_at >= @from_at::timestamptz AND x.created_at < @to_at::timestamptz)::int AS runs;
