-- +goose Up

-- India's trade deals with Europe, one page each, loaded from data/seed/deals.yaml.
-- The whole page is one document, like a guide.
CREATE TABLE catalog.deal (
  slug     text PRIMARY KEY,
  position int  NOT NULL,
  content  jsonb NOT NULL
);

-- +goose Down
DROP TABLE catalog.deal;
