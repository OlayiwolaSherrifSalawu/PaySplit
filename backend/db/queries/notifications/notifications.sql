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

-- name: PushSubscriptions :many
SELECT endpoint, p256dh, auth FROM push_subscriptions WHERE user_id = $1 ORDER BY created_at;

-- name: UpsertPushSubscription :exec
-- An endpoint is one browser. Signing in there as someone else moves it.
INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth)
VALUES ($1, $2, $3, $4)
ON CONFLICT (endpoint) DO UPDATE SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth;

-- name: DeletePushSubscription :exec
DELETE FROM push_subscriptions WHERE endpoint = $1;

-- name: DeleteUserPushSubscription :exec
DELETE FROM push_subscriptions WHERE user_id = $1 AND endpoint = $2;

-- name: Phone :one
-- The number given in verification; '' when there's none.
SELECT COALESCE((SELECT phone FROM kyc_cases WHERE user_id = $1), '')::text;
