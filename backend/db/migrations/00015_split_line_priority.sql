-- +goose Up

-- FR-20: history shows each line's priority as it was when the split ran,
-- not the rule's priority today. Lines written before this column existed
-- fall back to the rule's current priority when read.
ALTER TABLE split_lines ADD COLUMN priority int CHECK (priority BETWEEN 1 AND 10);

-- +goose Down
ALTER TABLE split_lines DROP COLUMN priority;
