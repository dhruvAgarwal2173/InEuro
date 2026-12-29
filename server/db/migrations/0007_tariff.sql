-- +goose Up

-- India's tariff schedule (ITC-HS) as DGFT publishes it: every chapter, heading, subheading and
-- 8-digit tariff item with its official description. Refreshed on a schedule (source `dgft-itchs`).
-- catalog.product is built from this table together with the scheme rate lists.
CREATE TABLE catalog.tariff_line (
  code        text PRIMARY KEY,             -- 2, 4, 6 or 8 digits
  description text NOT NULL,                -- as published, whitespace tidied
  level       int  NOT NULL CHECK (level IN (2, 4, 6, 8)),
  seen_at     timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE catalog.tariff_line;
