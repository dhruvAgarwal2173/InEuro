-- +goose Up

-- Names owners use for their goods that the official tariff wording does not contain
-- ("diya", "achar", "coco peat"), each pointing at the place in the tariff where that
-- product is classified. Loaded from data/seed/aliases.yaml by `make seed`.
CREATE TABLE catalog.product_alias (
  term     text    NOT NULL CHECK (term = lower(term) AND term <> ''),   -- as an owner says it
  target   text    NOT NULL CHECK (target ~ '^([0-9]{4}|[0-9]{6}|[0-9]{8})$'), -- heading, subheading or tariff line
  note     text    NOT NULL DEFAULT '',     -- why, for the reviewer
  reviewed boolean NOT NULL DEFAULT false,  -- a person has checked this mapping
  PRIMARY KEY (term, target)
);

-- +goose Down
DROP TABLE catalog.product_alias;
