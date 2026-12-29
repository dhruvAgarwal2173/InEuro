-- +goose Up

-- International HS heading (4-digit) and subheading (6-digit) names. They give context to
-- schedule lines such as "Of coconut shell", which only make sense under "Wood charcoal".
CREATE TABLE catalog.hs_heading (
  code        text PRIMARY KEY,
  description text NOT NULL
);
GRANT SELECT ON catalog.hs_heading TO role_api;

-- +goose Down
DROP TABLE catalog.hs_heading;
