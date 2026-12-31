-- +goose Up

-- What a product needs before it can be exported, beyond the IEC: a licence or registration, a
-- council membership, or a warning that the export rule for the goods changes often.
-- Loaded from data/seed/licences.yaml, emptied and refilled by each seed, like catalog.action.
-- `content` is catalog.Licence as JSON. `need` is repeated as a column so it can be queried.
CREATE TABLE catalog.licence (
  id       text PRIMARY KEY CHECK (id ~ '^[a-z0-9-]+$'),
  position int   NOT NULL,
  need     text  NOT NULL CHECK (need IN ('law', 'benefits', 'buyer', 'policy')),
  content  jsonb NOT NULL
);

-- Which products a licence is for: every tariff code that starts with hs_prefix.
-- hs_prefix is a chapter, heading, subheading or item of India's own schedule. The tariff
-- refresh deletes and reloads catalog.tariff_line in one transaction, so the check waits for
-- the commit: a refresh that drops a code still named here fails, and says which.
CREATE TABLE catalog.licence_product (
  licence_id text NOT NULL REFERENCES catalog.licence(id) ON DELETE CASCADE,
  hs_prefix  text NOT NULL CHECK (hs_prefix ~ '^([0-9]{2}|[0-9]{4}|[0-9]{6}|[0-9]{8})$')
             REFERENCES catalog.tariff_line(code) DEFERRABLE INITIALLY DEFERRED,
  PRIMARY KEY (licence_id, hs_prefix)
);
CREATE INDEX licence_product_prefix ON catalog.licence_product (hs_prefix);

-- Which products an official notice about export policy is about. Rebuilt whole by the watcher
-- and by each seed, from the notice's title: a tariff code printed in it, or a word that a
-- `policy` row of catalog.licence watches for (then licence_id says which row).
-- hs_prefix has no foreign key: a notice can name a code that has since left the schedule.
CREATE TABLE catalog.notice_product (
  source_item_id bigint NOT NULL REFERENCES catalog.source_item(id) ON DELETE CASCADE,
  hs_prefix      text   NOT NULL CHECK (hs_prefix ~ '^([0-9]{2}|[0-9]{4}|[0-9]{6}|[0-9]{8})$'),
  licence_id     text   REFERENCES catalog.licence(id) ON DELETE CASCADE,
  PRIMARY KEY (source_item_id, hs_prefix)
);
CREATE INDEX notice_product_prefix ON catalog.notice_product (hs_prefix);

GRANT SELECT ON catalog.licence, catalog.licence_product, catalog.notice_product TO role_api;

-- +goose Down
DROP TABLE catalog.notice_product;
DROP TABLE catalog.licence_product;
DROP TABLE catalog.licence;
