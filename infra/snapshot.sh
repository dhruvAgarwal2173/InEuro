#!/usr/bin/env bash
# The catalogue data as one file, so a fresh copy of this project starts in seconds
# instead of downloading and reading the official files again.
#
#   infra/snapshot.sh save      write infra/snapshot/catalog.sql.gz from the local database
#   infra/snapshot.sh restore   load it into the local database (only into empty tables: see run.sh)
#
# What is in it: the catalog and app schemas (schemes, guides, tariff lines, products, trade
# figures, translations, settings). What is not: visitor analytics, and the product vectors
# (they are large and are made again with `./run.sh --spend`, which uses paid credits).
set -euo pipefail
cd "$(dirname "$0")/.."
FILE=infra/snapshot/catalog.sql.gz
db() { docker compose -f infra/docker-compose.yml exec -T db sh -c "$1"; }
PRODUCT_COLS="hs_code, description, chapter, heading, group_title, search_text, source"

case "${1:-}" in
  save)
    mkdir -p infra/snapshot
    {
      db 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --data-only --no-owner --schema=catalog --schema=app --exclude-table-data=catalog.product 2>/dev/null'
      echo "COPY catalog.product ($PRODUCT_COLS) FROM stdin;"
      db "psql -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -c 'COPY (SELECT $PRODUCT_COLS FROM catalog.product ORDER BY hs_code) TO stdout'"
      echo '\.'
    } | gzip -9 >"$FILE"
    echo "wrote $FILE ($(du -h "$FILE" | cut -f1))"
    ;;
  restore)
    [[ -f "$FILE" ]] || { echo "no $FILE" >&2; exit 1; }
    {
      # Foreign keys are checked at the end of the load, not row by row; the tables are emptied first
      # so rows that the migrations put in do not collide with the same rows in the file.
      echo "SET session_replication_role = replica;"
      echo "DO \$\$ DECLARE t text; BEGIN FOR t IN SELECT quote_ident(schemaname)||'.'||quote_ident(tablename) FROM pg_tables WHERE schemaname IN ('catalog','app') LOOP EXECUTE 'TRUNCATE '||t||' CASCADE'; END LOOP; END \$\$;"
      gunzip -c "$FILE"
    } | db 'psql -q -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 --single-transaction' >/dev/null
    ;;
  *) sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
