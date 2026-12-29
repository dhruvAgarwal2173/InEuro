-- +goose Up

-- The steps a plan can show under "Your next steps", loaded from data/seed/actions.yaml.
-- Emptied and refilled by each seed, like guides and journeys. `position` is the order in the file,
-- which is the order shown. `content` is catalog.Action as JSON.
CREATE TABLE catalog.action (
  id       text PRIMARY KEY CHECK (id ~ '^[a-z0-9-]+$'),
  position int   NOT NULL,
  content  jsonb NOT NULL
);

GRANT SELECT ON catalog.action TO role_api;

-- +goose Down
DROP TABLE catalog.action;
