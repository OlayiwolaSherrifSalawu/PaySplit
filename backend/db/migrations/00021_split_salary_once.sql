-- +goose Up

-- Which salary payments a run has split (FR-18): each payment once, ever,
-- whether the automatic split or Run Now gets to it first. The primary key
-- is the guarantee. A run that allocated nothing adds no row, so its
-- salary can still be split after the rules are fixed.
CREATE TABLE split_execution_payments (
    salary_payment_id uuid PRIMARY KEY REFERENCES salary_payments (id),
    execution_id      uuid NOT NULL REFERENCES split_executions (id)
);
CREATE INDEX split_execution_payments_execution_idx ON split_execution_payments (execution_id);

CREATE TRIGGER split_execution_payments_append_only BEFORE UPDATE OR DELETE ON split_execution_payments
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- Payments split before this table existed: an automatic run split its own
-- payment; a Run Now split the whole balance, so every payment before it.
INSERT INTO split_execution_payments (salary_payment_id, execution_id)
SELECT DISTINCT ON (sp.id) sp.id, e.id
FROM salary_payments sp
JOIN split_executions e ON e.user_id = sp.user_id AND e.allocated_kobo > 0
     AND (e.salary_payment_id = sp.id OR (e.trigger = 'manual' AND e.created_at >= sp.created_at))
ORDER BY sp.id, e.created_at;

-- +goose Down
DROP TABLE split_execution_payments;
