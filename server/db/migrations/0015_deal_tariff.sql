-- +goose Up

-- What a trade deal does to the duty on each product in the importing market, read from the
-- deal's own tariff schedule. One row per tariff line of the importing side (for the EU, its
-- 8-digit CN code). Indian tariff lines meet these at the first six digits (hs6).
CREATE TABLE catalog.deal_tariff (
  deal        text NOT NULL,                       -- catalog.deal.slug, e.g. 'eu'
  code        text NOT NULL CHECK (code ~ '^[0-9]{8}$'),
  hs6         text GENERATED ALWAYS AS (left(code, 6)) STORED,
  description text NOT NULL,                       -- as printed in the schedule
  base_rate   text NOT NULL,                       -- the duty before the deal, as printed ('12', '53.6 EUR/100 kg')
  base_pct    numeric,                             -- the same as a number when it is a plain percentage
  category    text NOT NULL,                       -- staging category as printed ('A', 'B5', 'TRQ-EU Steel')
  outcome     text NOT NULL CHECK (outcome IN ('free_now', 'staged', 'partial', 'quota', 'excluded')),
  free_year   int  NOT NULL DEFAULT 0,             -- year of the deal in which duty reaches zero (1 = the day it starts); 0 = never, or only within a quota
  PRIMARY KEY (deal, code)
);
CREATE INDEX deal_tariff_hs6_idx ON catalog.deal_tariff (deal, hs6);

-- How much the importing market buys of each product in a year, from India and from all outside suppliers.
CREATE TABLE catalog.deal_trade (
  deal       text   NOT NULL,
  hs6        text   NOT NULL CHECK (hs6 ~ '^[0-9]{6}$'),
  year       int    NOT NULL,
  from_india bigint NOT NULL DEFAULT 0,            -- in the market's currency (euros for the EU)
  from_all   bigint NOT NULL DEFAULT 0,
  loaded_on  date   NOT NULL DEFAULT current_date,  -- the day the figures were read; the publisher asks for it in the source line
  PRIMARY KEY (deal, hs6, year)
);

GRANT SELECT ON catalog.deal_tariff, catalog.deal_trade TO role_api;

-- +goose Down
DROP TABLE catalog.deal_trade;
DROP TABLE catalog.deal_tariff;
