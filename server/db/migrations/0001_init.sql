-- +goose Up

-- Group roles. Logins (api_user, ingest_user) are created per environment and added to these.
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'role_api') THEN CREATE ROLE role_api NOLOGIN; END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'role_ingest') THEN CREATE ROLE role_ingest NOLOGIN; END IF;
END $$;
-- +goose StatementEnd

CREATE SCHEMA catalog;    -- schemes and their sources: written by ingest, read by api
CREATE SCHEMA analytics;  -- anonymous usage events: written by api only

CREATE TABLE catalog.source (
  id                   text PRIMARY KEY,
  name                 text NOT NULL,
  url                  text NOT NULL,
  adapter              text NOT NULL,
  interval_minutes     int  NOT NULL DEFAULT 240,
  robots_note          text NOT NULL DEFAULT '',
  enabled              boolean NOT NULL DEFAULT true,
  last_checked_at      timestamptz,
  last_changed_at      timestamptz,
  last_status          text NOT NULL DEFAULT '',
  consecutive_failures int  NOT NULL DEFAULT 0
);

CREATE TABLE catalog.source_snapshot (
  id         bigserial PRIMARY KEY,
  source_id  text NOT NULL REFERENCES catalog.source(id),
  fetched_at timestamptz NOT NULL DEFAULT now(),
  sha256     text NOT NULL,   -- of the parsed content, not the raw page
  body       bytea NOT NULL   -- raw page as fetched; moves to object storage later
);
CREATE INDEX ON catalog.source_snapshot (source_id, fetched_at DESC);

CREATE TABLE catalog.source_item (
  id            bigserial PRIMARY KEY,
  source_id     text NOT NULL REFERENCES catalog.source(id),
  external_key  text NOT NULL,
  number        text NOT NULL DEFAULT '',
  item_date     date,
  title         text NOT NULL,
  url           text NOT NULL DEFAULT '',
  first_seen_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (source_id, external_key)
);

CREATE TABLE catalog.ingest_run (
  id              bigserial PRIMARY KEY,
  started_at      timestamptz NOT NULL DEFAULT now(),
  finished_at     timestamptz,
  sources_checked int NOT NULL DEFAULT 0,
  sources_changed int NOT NULL DEFAULT 0,
  items_new       int NOT NULL DEFAULT 0,
  errors          jsonb NOT NULL DEFAULT '[]'
);

CREATE TABLE catalog.scheme (
  slug            text PRIMARY KEY,
  name            text NOT NULL,
  body            text NOT NULL DEFAULT '',
  category        text NOT NULL,
  status          text NOT NULL CHECK (status IN ('active','expiring','expired','announced')),
  valid_to        date,
  watch_keywords  text[] NOT NULL DEFAULT '{}',
  current_version int  NOT NULL DEFAULT 1,
  updated_at      timestamptz NOT NULL DEFAULT now()
);

-- Append-only: every published state of a scheme is kept.
CREATE TABLE catalog.scheme_version (
  scheme_slug  text NOT NULL REFERENCES catalog.scheme(slug),
  version      int  NOT NULL,
  content      jsonb NOT NULL,
  verification text NOT NULL CHECK (verification IN ('primary','secondary','unverified')),
  verified_at  timestamptz,
  verified_by  text NOT NULL DEFAULT '',
  created_at   timestamptz NOT NULL DEFAULT now(),
  created_by   text NOT NULL,
  PRIMARY KEY (scheme_slug, version)
);

CREATE TABLE catalog.review_item (
  id             bigserial PRIMARY KEY,
  kind           text NOT NULL CHECK (kind IN ('new_notice','scheme_change')),
  source_item_id bigint REFERENCES catalog.source_item(id),
  scheme_slugs   text[] NOT NULL DEFAULT '{}',
  title          text NOT NULL,
  detail         jsonb NOT NULL DEFAULT '{}',
  status         text NOT NULL DEFAULT 'open' CHECK (status IN ('open','approved','dismissed')),
  created_at     timestamptz NOT NULL DEFAULT now(),
  resolved_at    timestamptz,
  resolved_by    text NOT NULL DEFAULT ''
);
CREATE INDEX ON catalog.review_item (status, created_at DESC);

-- No user id, no IP address, no free text. See docs/PLAN.md section 10.
CREATE TABLE analytics.event (
  id          bigserial PRIMARY KEY,
  received_at timestamptz NOT NULL DEFAULT now(),
  sid         text NOT NULL,
  lang        text NOT NULL DEFAULT '',
  app         text NOT NULL DEFAULT '',
  device      text NOT NULL DEFAULT '',
  conn        text NOT NULL DEFAULT '',
  name        text NOT NULL,
  screen      text NOT NULL DEFAULT '',
  step        text NOT NULL DEFAULT '',
  ts          timestamptz NOT NULL,
  dur_ms      int NOT NULL DEFAULT 0,
  props       jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX ON analytics.event (received_at);
CREATE INDEX ON analytics.event (name, received_at);

-- ingest: full control of the catalogue, nothing else.
GRANT USAGE ON SCHEMA catalog TO role_ingest;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA catalog TO role_ingest;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA catalog TO role_ingest;
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO role_ingest;
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog GRANT USAGE, SELECT ON SEQUENCES TO role_ingest;

-- api: reads the catalogue, resolves review items (admin), writes analytics.
GRANT USAGE ON SCHEMA catalog TO role_api;
GRANT SELECT ON ALL TABLES IN SCHEMA catalog TO role_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog GRANT SELECT ON TABLES TO role_api;
GRANT UPDATE (status, resolved_at, resolved_by) ON catalog.review_item TO role_api;
GRANT USAGE ON SCHEMA analytics TO role_api;
GRANT SELECT, INSERT, DELETE ON analytics.event TO role_api;
GRANT USAGE ON SEQUENCE analytics.event_id_seq TO role_api;

-- +goose Down
DROP SCHEMA analytics CASCADE;
DROP SCHEMA catalog CASCADE;
