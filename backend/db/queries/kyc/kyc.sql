-- name: GetCase :one
SELECT * FROM kyc_cases WHERE user_id = $1;

-- name: GetCaseForUpdate :one
-- Locks the row until the transaction ends. NOWAIT: if another submission
-- for this user already holds it (it is waiting on the provider), fail at
-- once with SQLSTATE 55P03 instead of queueing. A queued request would hold
-- a pooled connection for the whole provider call.
SELECT * FROM kyc_cases WHERE user_id = $1 FOR UPDATE NOWAIT;

-- name: UpsertCase :exec
INSERT INTO kyc_cases (user_id, country, phone, status, id_type, id_last4, identity_passed_at,
                       selfie_passed_at, approved_at, identity_attempts, selfie_attempts,
                       last_failure, created_at, updated_at, id_fingerprint)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13, $14)
ON CONFLICT (user_id) DO UPDATE SET
    country = EXCLUDED.country, phone = EXCLUDED.phone, status = EXCLUDED.status,
    id_type = EXCLUDED.id_type, id_last4 = EXCLUDED.id_last4,
    identity_passed_at = EXCLUDED.identity_passed_at, selfie_passed_at = EXCLUDED.selfie_passed_at,
    approved_at = EXCLUDED.approved_at, identity_attempts = EXCLUDED.identity_attempts,
    selfie_attempts = EXCLUDED.selfie_attempts, last_failure = EXCLUDED.last_failure,
    updated_at = EXCLUDED.updated_at, id_fingerprint = EXCLUDED.id_fingerprint;

-- name: FingerprintInUse :one
-- Is this ID already bound to another customer's case?
SELECT EXISTS (SELECT 1 FROM kyc_cases WHERE id_fingerprint = $1 AND user_id <> $2);

-- name: CountChecksSince :one
-- Provider calls (every outcome, errors included) for the per-user cap.
SELECT count(*) FROM kyc_checks WHERE user_id = $1 AND created_at > $2;

-- name: InsertCheck :exec
INSERT INTO kyc_checks (user_id, kind, id_type, outcome, reason, scores, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: InsertAudit :exec
INSERT INTO audit_events (actor_user_id, actor_role, action, target_type, target_id, ip, user_agent, metadata, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: Contact :one
SELECT first_name, email FROM users WHERE id = $1;
