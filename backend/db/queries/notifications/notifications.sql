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

-- name: Inbox :many
-- The newest 30 in-app notices.
SELECT id, event, title, body, read_at, created_at FROM notifications
WHERE user_id = $1
ORDER BY created_at DESC, id
LIMIT 30;

-- name: UnreadCount :one
SELECT count(*)::int FROM notifications WHERE user_id = $1 AND read_at IS NULL;

-- name: MarkAllRead :exec
UPDATE notifications SET read_at = $2 WHERE user_id = $1 AND read_at IS NULL;
