-- name: GetSalaryDay :one
SELECT day FROM salary_schedules WHERE user_id = $1;

-- name: UpsertSalaryDay :exec
INSERT INTO salary_schedules (user_id, day, updated_at) VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE SET day = EXCLUDED.day, updated_at = EXCLUDED.updated_at;
