-- +goose Up

-- The conditions that decide whether a scheme is suggested to a business, and where it ranks.
-- Written by hand in data/seed/matching.yaml from each scheme's official eligibility text.
-- Code checks them; no language model chooses schemes.
ALTER TABLE catalog.scheme ADD COLUMN match jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE catalog.scheme DROP COLUMN match;
