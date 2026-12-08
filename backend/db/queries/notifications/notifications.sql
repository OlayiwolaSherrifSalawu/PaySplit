-- name: InsertNotification :one
-- No row back means the key was already notified: a replay.
INSERT INTO notifications (user_id, event, key, title, body, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (key) DO NOTHING
RETURNING id;

-- name: Preferences :many
SELECT event, channel, enabled FROM notification_preferences WHERE user_id = $1;

-- name: SetPreference :exec
INSERT INTO notification_preferences (user_id, event, channel, enabled, updated_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, event, channel) DO UPDATE SET enabled = EXCLUDED.enabled, updated_at = EXCLUDED.updated_at;
