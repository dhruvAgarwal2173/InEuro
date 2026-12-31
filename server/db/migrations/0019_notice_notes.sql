-- +goose Up

-- What an official notice about export policy decided, in plain words, read by hand from the
-- notice itself. Loaded from data/seed/notices.yaml, emptied and refilled by each seed.
-- A row is known by the notice's number and date, as DGFT prints them. source_item_id ties it
-- to the notice the watcher holds; it is filled when the links are rebuilt (after a seed, and
-- whenever the watcher finds a new notice), so a note written before its notice was seen is
-- joined as soon as the notice arrives.
CREATE TABLE catalog.notice_note (
  number         text NOT NULL,
  item_date      date NOT NULL,
  source_item_id bigint UNIQUE REFERENCES catalog.source_item(id) ON DELETE SET NULL,
  -- the export policy of the goods after the notice
  status         text NOT NULL CHECK (status IN ('free', 'free_with_conditions', 'restricted', 'prohibited', 'mixed', 'other')),
  says           text NOT NULL CHECK (length(says) BETWEEN 20 AND 320),
  -- the tariff codes the notice itself prints. Not empty: they replace the guess made from its title
  codes          text[] NOT NULL CHECK (cardinality(codes) > 0),
  -- the number of a later notice that replaced this one for the same goods: then it is no longer shown
  replaced_by    text NOT NULL DEFAULT '',
  checked        text NOT NULL,
  PRIMARY KEY (number, item_date)
);

GRANT SELECT ON catalog.notice_note TO role_api;

-- +goose Down
DROP TABLE catalog.notice_note;
