-- +goose Up

-- FR-09 / FR-12: wallets and beneficiaries carry a category (fixed lists from
-- the PRD) and optional details. Existing rows become "other".
ALTER TABLE wallets
    ADD COLUMN category    text NOT NULL DEFAULT 'other'
        CHECK (category IN ('savings', 'emergency', 'rent', 'bills', 'education', 'travel', 'investment', 'other')),
    ADD COLUMN description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 200);

ALTER TABLE beneficiaries
    ADD COLUMN nickname  text NOT NULL DEFAULT '' CHECK (char_length(nickname) <= 60),
    ADD COLUMN category  text NOT NULL DEFAULT 'other'
        CHECK (category IN ('family', 'personal', 'rent', 'utilities', 'education', 'bills', 'other')),
    ADD COLUMN narration text NOT NULL DEFAULT '' CHECK (char_length(narration) <= 100);

-- The narration is copied onto each transfer when it is created, so a later
-- edit doesn't change what an earlier transfer said.
ALTER TABLE transfers ADD COLUMN narration text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE transfers DROP COLUMN narration;
ALTER TABLE beneficiaries DROP COLUMN narration, DROP COLUMN category, DROP COLUMN nickname;
ALTER TABLE wallets DROP COLUMN description, DROP COLUMN category;
