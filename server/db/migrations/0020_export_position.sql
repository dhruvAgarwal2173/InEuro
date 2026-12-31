-- +goose Up

-- What the plan says about the export of one tariff code: the facts held about its goods (our
-- own rule rows, catalog.licence need = 'policy'; DGFT's notices, read in catalog.notice_note
-- or not yet), reconciled into one position when they are loaded. Rebuilt whole after every
-- seed and whenever the watcher stores a new notice (server/internal/ingest/reconcile.go has
-- the rules). Every part of the plan reads this table, so no two parts can disagree.
-- A code with no row has no fact about it.
CREATE TABLE catalog.export_position (
  code     text PRIMARY KEY CHECK (code ~ '^([0-9]{6}|[0-9]{8})$'),
  -- '' when nothing read says whether the goods may be exported
  status   text  NOT NULL CHECK (status IN ('', 'free', 'free_with_conditions', 'restricted', 'prohibited', 'varies')),
  -- {"facts": [...], "pending": [...]}: catalog.ExportPosition
  content  jsonb NOT NULL
);
GRANT SELECT ON catalog.export_position TO role_api;

-- Facts that could not be put in order are filed for a person to look at.
ALTER TABLE catalog.review_item DROP CONSTRAINT review_item_kind_check;
ALTER TABLE catalog.review_item ADD CONSTRAINT review_item_kind_check CHECK (kind IN ('new_notice', 'scheme_change', 'rule_conflict'));

-- +goose Down
DELETE FROM catalog.review_item WHERE kind = 'rule_conflict';
ALTER TABLE catalog.review_item DROP CONSTRAINT review_item_kind_check;
ALTER TABLE catalog.review_item ADD CONSTRAINT review_item_kind_check CHECK (kind IN ('new_notice', 'scheme_change'));
DROP TABLE catalog.export_position;
