-- +goose Up

-- One verification case per customer. Only outcomes are stored: never the
-- selfie, the ID photo, the provider's record, the full ID number or the
-- date of birth.
CREATE TABLE kyc_cases (
    user_id            uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    country            text,
    phone              text,
    status             text NOT NULL DEFAULT 'not_started' CHECK (status IN (
                           'not_started', 'in_progress', 'action_required', 'pending_review',
                           'approved', 'rejected', 'reverification_required')),
    id_type            text CHECK (id_type IN ('bvn', 'nin')),
    id_last4           text CHECK (id_last4 ~ '^[0-9]{4}$'),
    identity_passed_at timestamptz,
    selfie_passed_at   timestamptz,
    approved_at        timestamptz,
    identity_attempts  int NOT NULL DEFAULT 0,
    selfie_attempts    int NOT NULL DEFAULT 0,
    last_failure       text NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);

-- Every provider call's outcome, for audit. No personal data.
CREATE TABLE kyc_checks (
    id         bigserial PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('identity', 'selfie')),
    id_type    text NOT NULL CHECK (id_type IN ('bvn', 'nin')),
    outcome    text NOT NULL CHECK (outcome IN ('passed', 'failed', 'error')),
    reason     text NOT NULL DEFAULT '',
    scores     jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX kyc_checks_user_idx ON kyc_checks (user_id, created_at);

-- +goose StatementBegin
CREATE FUNCTION kyc_checks_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'kyc_checks is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER kyc_checks_append_only
    BEFORE UPDATE OR DELETE ON kyc_checks
    FOR EACH ROW EXECUTE FUNCTION kyc_checks_append_only();

-- Expected salary day of the month (FR-08). An estimate only: nothing is
-- ever triggered by the date itself.
CREATE TABLE salary_schedules (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    day        int NOT NULL CHECK (day BETWEEN 1 AND 31),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE salary_schedules;
DROP TRIGGER kyc_checks_append_only ON kyc_checks;
DROP TABLE kyc_checks;
DROP FUNCTION kyc_checks_append_only();
DROP TABLE kyc_cases;
