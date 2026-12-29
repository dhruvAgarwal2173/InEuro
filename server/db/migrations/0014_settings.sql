-- +goose Up

-- Settings an administrator can change while the app is running, without a new build.
-- The API reads them and serves the public ones to the website. Kept apart from the catalogue,
-- which the API may not write.
CREATE SCHEMA app;
CREATE TABLE app.setting (
  key        text PRIMARY KEY,
  value      jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);
GRANT USAGE ON SCHEMA app TO role_api;
GRANT SELECT, INSERT, UPDATE ON app.setting TO role_api;

-- +goose Down
DROP SCHEMA app CASCADE;
