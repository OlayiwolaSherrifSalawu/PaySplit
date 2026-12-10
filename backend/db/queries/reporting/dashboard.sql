-- name: DashboardFigures :one
-- The dashboard's numbers (FR-21), all from the ledger and the split
-- records. "This month" is [month_start, month_end) in Lagos time.
SELECT
    -- salary credited this month (a withdrawal back to salary isn't salary)
    (SELECT COALESCE(SUM(p.amount), 0) FROM postings p
     JOIN ledger_accounts la ON la.id = p.account_id
     JOIN journal_entries je ON je.id = p.entry_id
     WHERE la.kind = 'salary' AND la.owner_id = @user_id::uuid AND je.kind = 'salary_in'
       AND je.created_at >= @month_start::timestamptz AND je.created_at < @month_end::timestamptz)::bigint AS salary_received,
    -- allocated this month: wallet lines, plus transfers the bank has paid
    (SELECT COALESCE(SUM(l.allocated_kobo), 0) FROM split_lines l
     JOIN split_executions e ON e.id = l.execution_id
     LEFT JOIN transfers t ON t.split_line_id = l.id
     WHERE e.user_id = @user_id::uuid AND l.outcome = 'allocated'
       AND e.created_at >= @month_start::timestamptz AND e.created_at < @month_end::timestamptz
       AND (l.destination_kind = 'wallet' OR t.status = 'success'))::bigint AS allocated,
    (SELECT COALESCE(SUM(p.amount), 0) FROM postings p
     JOIN ledger_accounts la ON la.id = p.account_id
     WHERE la.kind = 'wallet' AND la.owner_id IN (SELECT w.id FROM wallets w WHERE w.user_id = @user_id::uuid))::bigint AS wallet_total,
    (SELECT COALESCE(SUM(p.amount), 0) FROM postings p
     JOIN ledger_accounts la ON la.id = p.account_id
     WHERE la.kind = 'salary' AND la.owner_id = @user_id::uuid)::bigint AS unallocated,
    (SELECT count(*) FROM split_rules r
     WHERE r.user_id = @user_id::uuid AND r.status = 'active' AND r.deleted_at IS NULL)::int AS active_rules,
    -- a salary that no split has run on since it arrived: only then does
    -- the dashboard offer Run Now, so leftovers aren't split twice
    EXISTS (SELECT 1 FROM salary_payments sp
            WHERE sp.user_id = @user_id::uuid
              AND NOT EXISTS (SELECT 1 FROM split_executions e
                              WHERE e.user_id = @user_id::uuid AND e.created_at >= sp.created_at))::bool AS unsplit_salary;
