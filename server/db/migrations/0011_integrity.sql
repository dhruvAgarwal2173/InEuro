-- +goose Up

-- Rules the code already relies on, now enforced by the database. No existing row breaks them.

-- A scheme's current version must exist. Checked at the end of the transaction, because the
-- seed writes the scheme row first and its version row a moment later.
ALTER TABLE catalog.scheme
  ADD CONSTRAINT scheme_current_version_fkey FOREIGN KEY (slug, current_version)
  REFERENCES catalog.scheme_version (scheme_slug, version) DEFERRABLE INITIALLY DEFERRED;

-- A product is one eight-digit tariff line, filed under its own chapter and heading.
ALTER TABLE catalog.product
  ADD CONSTRAINT product_code_shape CHECK (hs_code ~ '^[0-9]{8}$'),
  ADD CONSTRAINT product_code_prefix CHECK (chapter = left(hs_code, 2) AND heading = left(hs_code, 4));

-- +goose Down
ALTER TABLE catalog.product DROP CONSTRAINT product_code_prefix, DROP CONSTRAINT product_code_shape;
ALTER TABLE catalog.scheme DROP CONSTRAINT scheme_current_version_fkey;
