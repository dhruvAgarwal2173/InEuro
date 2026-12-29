-- +goose Up
-- A guide's whole page (title, summary, steps, sources, contact, details not published officially)
-- is one document, so it is stored as one.
DROP TABLE catalog.guide;
CREATE TABLE catalog.guide (
  slug       text PRIMARY KEY,
  position   int  NOT NULL DEFAULT 0,
  content    jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE catalog.guide;
CREATE TABLE catalog.guide (
  slug         text PRIMARY KEY,
  title        text NOT NULL,
  summary      text NOT NULL DEFAULT '',
  content      jsonb NOT NULL,
  sources      jsonb NOT NULL DEFAULT '[]',
  verification text NOT NULL CHECK (verification IN ('primary','secondary','unverified')),
  position     int  NOT NULL DEFAULT 0,
  updated_at   timestamptz NOT NULL DEFAULT now()
);
