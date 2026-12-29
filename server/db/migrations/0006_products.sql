-- +goose Up

CREATE EXTENSION IF NOT EXISTS vector;

-- A product is one tariff line an exporter can ship under.
CREATE TABLE catalog.product (
  hs_code      text PRIMARY KEY,           -- 8-digit Indian tariff item; 6-digit HS subheading where we hold no Indian line
  description  text NOT NULL,              -- as printed in the source, e.g. "Of coconut shell"
  chapter      text NOT NULL,              -- first 2 digits
  heading      text NOT NULL,              -- first 4 digits
  group_title  text NOT NULL DEFAULT '',   -- what the line sits under, from the HS nomenclature, e.g. "Wood; charcoal of nut or shell"
  search_text  text NOT NULL,              -- group_title and description together: the text that is embedded
  source       text NOT NULL,              -- 'rodtep-4r' or 'hs-2022'
  embedding    vector(768),                -- meaning of search_text (EmbeddingGemma 2); null until embedded
  embedded_of  text NOT NULL DEFAULT ''    -- the search_text the embedding was made from, to re-embed only what changed
);
CREATE INDEX product_embedding_idx ON catalog.product USING hnsw (embedding vector_cosine_ops);
CREATE INDEX product_heading_idx ON catalog.product (heading);

-- Which schemes cover which products, and at what rate where the scheme publishes one.
CREATE TABLE catalog.scheme_product (
  scheme_slug text NOT NULL REFERENCES catalog.scheme(slug) ON DELETE CASCADE,
  hs_code     text NOT NULL REFERENCES catalog.product(hs_code) ON DELETE CASCADE,
  basis       text NOT NULL CHECK (basis IN ('rate-schedule', 'chapter')),
                                           -- rate-schedule: the line is printed in the scheme's official rate list
                                           -- chapter: the scheme covers the whole tariff chapter the line is in
  rate_text   text NOT NULL DEFAULT '',    -- as printed, e.g. "0.5%" or "Rs 400"; empty when we hold no rate
  rate_pct    double precision,
  cap         double precision,            -- rupees per unit, when the schedule sets one
  uqc         text NOT NULL DEFAULT '',
  lookup_id   text REFERENCES catalog.lookup(id) ON DELETE SET NULL,  -- the reference list the rate came from
  PRIMARY KEY (scheme_slug, hs_code)
);
CREATE INDEX scheme_product_hs_idx ON catalog.scheme_product (hs_code);

-- +goose Down
DROP TABLE catalog.scheme_product;
DROP TABLE catalog.product;
