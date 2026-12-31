-- +goose Up

-- Where in a notice its decision is printed ("Paragraph 1, table row for 4401 31 00"), so a reader
-- can confirm it in the official PDF without reading all of it, and what the notice asks the
-- exporter to do, when it sets conditions. Both from data/seed/notices.yaml.
ALTER TABLE catalog.notice_note
  ADD COLUMN look text NOT NULL DEFAULT '' CHECK (length(look) <= 70),
  ADD COLUMN conditions text[] NOT NULL DEFAULT '{}' CHECK (cardinality(conditions) <= 3);

-- +goose Down
ALTER TABLE catalog.notice_note DROP COLUMN look, DROP COLUMN conditions;
