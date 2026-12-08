-- name: ClosureState :one
-- FR-25: what stands between a customer and closing their account: money
-- in the salary account or any wallet, and transfers still in flight.
SELECT
    (SELECT COALESCE(SUM(p.amount), 0) FROM postings p JOIN ledger_accounts la ON la.id = p.account_id
     WHERE (la.kind = 'salary' AND la.owner_id = @user_id::uuid)
        OR (la.kind = 'wallet' AND la.owner_id IN (SELECT w.id FROM wallets w WHERE w.user_id = @user_id::uuid)))::bigint AS balance,
    (SELECT count(*) FROM transfers t WHERE t.user_id = @user_id::uuid AND t.status = 'pending')::int AS pending_transfers;
