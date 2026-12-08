-- +goose Up

-- FR-33: an admin keeps a contact phone on their profile. A customer's
-- phone is the one given during verification (kyc_cases.phone).
ALTER TABLE users ADD COLUMN phone text CHECK (phone IS NULL OR phone ~ '^\+?[0-9]{10,15}$');

-- +goose Down
ALTER TABLE users DROP COLUMN phone;
