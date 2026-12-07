-- name: InsertAuditEvent :exec
INSERT INTO audit_events (actor_user_id, actor_role, action, target_type, target_id, ip, user_agent, metadata, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
