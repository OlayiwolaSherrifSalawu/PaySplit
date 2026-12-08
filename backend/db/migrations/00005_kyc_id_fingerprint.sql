-- +goose Up

-- A keyed fingerprint of the full ID number: HMAC-SHA256(ID_HASH_KEY,
-- "type:number"). It ties the selfie to the exact ID that passed the identity
-- check, and the unique index makes one ID verify one account. The number
-- itself is still never stored, and without the key the fingerprint can't
-- be reversed by trying all 10^11 numbers.
ALTER TABLE kyc_cases ADD COLUMN id_fingerprint bytea;
CREATE UNIQUE INDEX kyc_cases_id_fingerprint_key ON kyc_cases (id_fingerprint);

-- +goose Down
DROP INDEX kyc_cases_id_fingerprint_key;
ALTER TABLE kyc_cases DROP COLUMN id_fingerprint;
