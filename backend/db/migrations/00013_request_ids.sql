-- +goose Up

-- FR-18: Run Now carries a request ID made by the browser. A retry with the
-- same ID finds the first run instead of splitting again. Automatic runs
-- have none (their salary payment is their key).
ALTER TABLE split_executions ADD COLUMN request_id uuid;
CREATE UNIQUE INDEX split_executions_request_key ON split_executions (user_id, request_id) WHERE request_id IS NOT NULL;

-- +goose Down
DROP INDEX split_executions_request_key;
ALTER TABLE split_executions DROP COLUMN request_id;
