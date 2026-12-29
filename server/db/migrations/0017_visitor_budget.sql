-- +goose Up

-- Who uses the paid features, and how much they have spent.
--
-- This is PERSONAL DATA (a network address, a cookie id, a device description), unlike everything
-- in `catalog`. It lives in its own schema so that it is never caught by the catalogue snapshot
-- (infra/snapshot.sh saves `catalog` and `app` only) and so that a read-only tool can be kept out.
-- Rows are removed or blanked after `visitor_retention_days` (a setting, 90 by default) by the
-- API's own retention job; see docs/SCHEMA.md and docs/PRIVACY-DRAFT.md.
CREATE SCHEMA usage;

-- One row per browser that used a paid feature or sent analytics: when it was first and last
-- seen, and the LATEST address and device description (earlier ones are overwritten, not kept).
CREATE TABLE usage.visitor (
  id              text PRIMARY KEY CHECK (id ~ '^[A-Za-z0-9_-]{22}$'),  -- random; the value inside the signed cookie
  first_seen      timestamptz NOT NULL DEFAULT now(),
  last_seen       timestamptz NOT NULL DEFAULT now(),
  addr            inet,                       -- the visitor's network address, as received
  no_track        boolean NOT NULL DEFAULT false, -- the browser sent Do Not Track or Global Privacy Control: nothing below is filled
  user_agent      text NOT NULL DEFAULT '',   -- the browser's User-Agent string, at most 300 characters
  device_class    text NOT NULL DEFAULT '',   -- phone, tablet, desktop, bot, unknown (worked out from user_agent)
  os              text NOT NULL DEFAULT '',
  browser         text NOT NULL DEFAULT '',
  accept_language text NOT NULL DEFAULT '',
  country         text NOT NULL DEFAULT '',   -- two letters, from Cloudflare
  region          text NOT NULL DEFAULT '',
  city            text NOT NULL DEFAULT '',
  asn             bigint,                     -- the number of the network (internet provider) the address belongs to
  network         text NOT NULL DEFAULT '',   -- that network's name
  screen_w        int,                        -- these seven are sent by the website's tracker, when it sends them
  screen_h        int,
  viewport_w      int,
  viewport_h      int,
  device_memory   real,
  conn            text NOT NULL DEFAULT '',
  timezone        text NOT NULL DEFAULT ''
);
CREATE INDEX ON usage.visitor (last_seen);
CREATE INDEX ON usage.visitor (addr);

-- One row per paid request that cost something. Never any text or audio: only who, when,
-- which route and how many credits. `microcredits` is millionths of a Sarvam credit (1 credit = Rs 1).
CREATE TABLE usage.ledger (
  id           bigserial PRIMARY KEY,
  at           timestamptz NOT NULL DEFAULT now(),
  day          date NOT NULL,                 -- the day in India (IST); the daily caps count by it
  visitor      text,                          -- usage.visitor.id; NULL without a cookie, and after the retention period
  addr         inet,                          -- the visitor's address; NULL after the retention period
  addr_key     text,                          -- what the per-address cap counts by: the IPv4 address, or the IPv6 /64 network
  route        text NOT NULL,                 -- intake, voice, translate, speak, lookup
  device_class text NOT NULL DEFAULT '',
  microcredits bigint NOT NULL CHECK (microcredits >= 0)
);
CREATE INDEX ON usage.ledger (day, addr_key);
CREATE INDEX ON usage.ledger (visitor) WHERE visitor IS NOT NULL;
CREATE INDEX ON usage.ledger (addr) WHERE addr IS NOT NULL;
CREATE INDEX ON usage.ledger (at);

-- Analytics events now say which visitor and address sent them, and the kind of device.
-- (0001 created this table with "no user id, no IP address"; that is no longer true.)
ALTER TABLE analytics.event
  ADD COLUMN visitor      text,
  ADD COLUMN addr         inet,
  ADD COLUMN device_class text NOT NULL DEFAULT '',
  ADD COLUMN country      text NOT NULL DEFAULT '';
CREATE INDEX ON analytics.event (visitor) WHERE visitor IS NOT NULL;
CREATE INDEX ON analytics.event (addr) WHERE addr IS NOT NULL;

GRANT USAGE ON SCHEMA usage TO role_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON usage.visitor, usage.ledger TO role_api;
GRANT USAGE ON SEQUENCE usage.ledger_id_seq TO role_api;
-- the retention job blanks these two columns on old events
GRANT UPDATE (visitor, addr) ON analytics.event TO role_api;

-- +goose Down
REVOKE UPDATE (visitor, addr) ON analytics.event FROM role_api;
ALTER TABLE analytics.event DROP COLUMN visitor, DROP COLUMN addr, DROP COLUMN device_class, DROP COLUMN country;
DROP SCHEMA usage CASCADE;
