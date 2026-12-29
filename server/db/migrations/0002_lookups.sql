-- +goose Up

-- A lookup is an official reference list shown inside the site (for example RoDTEP Appendix 4R).
CREATE TABLE catalog.lookup (
  id             text PRIMARY KEY,
  title          text NOT NULL,
  source_title   text NOT NULL,
  source_url     text NOT NULL,
  effective_from date,
  not_applied    jsonb NOT NULL DEFAULT '[]',  -- later official changes not yet merged in
  row_count      int NOT NULL DEFAULT 0,
  loaded_at      timestamptz
);

CREATE TABLE catalog.rodtep_rate (
  lookup_id   text NOT NULL REFERENCES catalog.lookup(id) ON DELETE CASCADE,
  entry       int  NOT NULL,          -- serial number in the official schedule
  hs_code     text NOT NULL,          -- 8-digit tariff item
  description text NOT NULL,
  uqc         text NOT NULL DEFAULT '',
  rate_text   text NOT NULL DEFAULT '',  -- exactly as printed, e.g. "0.5%" or "NIL"
  rate_pct    double precision,
  cap         double precision,          -- rupees per unit, when the schedule sets one
  PRIMARY KEY (lookup_id, entry)
);
CREATE INDEX ON catalog.rodtep_rate (hs_code);

-- +goose Down
DROP TABLE catalog.rodtep_rate;
DROP TABLE catalog.lookup;
