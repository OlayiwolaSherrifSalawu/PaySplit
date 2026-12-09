-- +goose Up

-- 00015 limited a line's priority to 1-10, the range the API takes now. But
-- rules saved before M5 can have any priority up to 999 (split_rules allows
-- it), and those rules must keep running. A line records whatever priority
-- its rule had, so it takes the rule's range.
ALTER TABLE split_lines DROP CONSTRAINT split_lines_priority_check;
ALTER TABLE split_lines ADD CONSTRAINT split_lines_priority_check CHECK (priority BETWEEN 1 AND 999);

-- +goose Down
ALTER TABLE split_lines DROP CONSTRAINT split_lines_priority_check;
ALTER TABLE split_lines ADD CONSTRAINT split_lines_priority_check CHECK (priority BETWEEN 1 AND 10);
