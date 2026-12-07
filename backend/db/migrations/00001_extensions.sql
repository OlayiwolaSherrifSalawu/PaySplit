-- +goose Up
-- pgcrypto: gen_random_uuid() for primary keys, digest() for hashing tokens.
CREATE EXTENSION IF NOT EXISTS pgcrypto;
-- citext: case-insensitive text, so "Ada@Mail.com" and "ada@mail.com" are the same email.
CREATE EXTENSION IF NOT EXISTS citext;

-- +goose Down
DROP EXTENSION IF EXISTS citext;
DROP EXTENSION IF EXISTS pgcrypto;
