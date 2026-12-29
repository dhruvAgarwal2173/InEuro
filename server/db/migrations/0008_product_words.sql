-- +goose Up

-- Word search beside meaning search: "t-shirts" should find the lines that say "T-shirts"
-- even when the embedding ranks raw cotton closer.
ALTER TABLE catalog.product
  ADD COLUMN search_words tsvector GENERATED ALWAYS AS (to_tsvector('english', search_text)) STORED;
CREATE INDEX product_words_idx ON catalog.product USING gin (search_words);

-- +goose Down
ALTER TABLE catalog.product DROP COLUMN search_words;
