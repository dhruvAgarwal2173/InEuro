#!/usr/bin/env bash
# Loads the saved catalogue (infra/snapshot/catalog.sql.gz) into a MANAGED database such as Neon.
#
#   deploy/fly/load-snapshot.sh "postgresql://neondb_owner:...@ep-xxxx.ap-southeast-1.aws.neon.tech/neondb?sslmode=require"
#
# Give the OWNER login on the DIRECT host (not the -pooler one), after the migrations have run.
# It empties the catalogue and settings tables and fills them from the file, in one transaction:
# if anything fails, nothing is changed. Visitor data and analytics are not in the file.
#
# Why not infra/snapshot.sh restore: that one switches foreign-key checks off for the load
# (SET session_replication_role = replica), which only a superuser may do, and a managed
# database gives you no superuser. Here the product table is loaded first instead, because it
# is the one table the file has out of order.
#
# psql is run inside the project's own database container (docker compose), so that it is the
# same version as the pg_dump that wrote the file. The local database must be up: `make up`.
set -euo pipefail
cd "$(dirname "$0")/../.."
URL="${1:-}"
FILE=infra/snapshot/catalog.sql.gz
[[ -n "$URL" ]] || { sed -n '2,6p' "$0" | sed 's/^# \{0,1\}//'; exit 2; }
[[ -f "$FILE" ]] || { echo "no $FILE" >&2; exit 1; }
START='^COPY catalog\.product \('
{
  echo "SET client_encoding = 'UTF8'; SET client_min_messages = warning;"
  echo "DO \$\$ DECLARE t text; BEGIN FOR t IN SELECT quote_ident(schemaname)||'.'||quote_ident(tablename) FROM pg_tables WHERE schemaname IN ('catalog','app') LOOP EXECUTE 'TRUNCATE '||t||' CASCADE'; END LOOP; END \$\$;"
  gunzip -c "$FILE" | awk -v start="$START" '$0 ~ start {on=1} on'          # products first
  gunzip -c "$FILE" | awk -v start="$START" '$0 ~ start {off=1} !off'       # then everything else
} | docker compose -f infra/docker-compose.yml exec -T db psql "$URL" -q -v ON_ERROR_STOP=1 --single-transaction >/dev/null
echo "loaded $FILE"
echo "Search by meaning needs the product vectors, which are not in the file. To make them (paid, about 12,600 descriptions):"
echo "  make products INGEST_DATABASE_URL='<the ingest_user address>'"
