-- +goose Up

-- Walkthroughs not tied to one scheme (for example creating a government account).
CREATE TABLE catalog.guide (
  slug         text PRIMARY KEY,
  title        text NOT NULL,
  summary      text NOT NULL DEFAULT '',
  content      jsonb NOT NULL,          -- catalog.Guide
  sources      jsonb NOT NULL DEFAULT '[]',
  verification text NOT NULL CHECK (verification IN ('primary','secondary','unverified')),
  position     int  NOT NULL DEFAULT 0,
  updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Starting paths through the site, one per kind of user.
CREATE TABLE catalog.journey (
  id       text PRIMARY KEY,
  position int  NOT NULL DEFAULT 0,
  content  jsonb NOT NULL
);

-- +goose Down
DROP TABLE catalog.journey;
DROP TABLE catalog.guide;
