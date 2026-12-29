#!/usr/bin/env bash
# Runs the API for the public site on this computer, beside your normal local setup.
#
#   deploy/serve-api.sh                       start it on port 8090 (stop with Ctrl-C)
#   deploy/serve-api.sh --print-proxy-secret  print the Worker's secret, to pipe into wrangler:
#                                             deploy/serve-api.sh --print-proxy-secret | (cd deploy/worker && bunx wrangler@latest secret put PROXY_SECRET)
#
# Why a second API and not ./run.sh's: the public one must refuse every request that did not
# come through the Cloudflare Worker (PROXY_SECRET) and read visitors' addresses from the
# Worker's headers (TRUST_PROXY). With those set, http://localhost:3000 could no longer reach
# it. So ./run.sh keeps its API on 8080 for development, and this one listens on 8090 for the
# tunnel. Both use the same database.
#
# The first run makes deploy/.env with three random secrets (never committed, never printed
# except by --print-proxy-secret). The Sarvam key is read from the project's .env as usual.
set -euo pipefail
cd "$(dirname "$0")/.."

die() { printf '\033[31m   x %s\033[0m\n' "$*" >&2; exit 1; }
SECRETS="${DEPLOY_ENV:-deploy/.env}"   # DEPLOY_ENV: another secrets file, for trying this script out without touching the real one

if [[ ! -f "$SECRETS" ]]; then
  command -v openssl >/dev/null || die "Please install openssl (it makes the secrets)."
  umask 077
  {
    echo "# Made by deploy/serve-api.sh. Keep this file; never commit it."
    echo "# PROXY_SECRET: the same value is the Worker's PROXY_SECRET secret."
    echo "# VISITOR_SECRET: signs visitor cookies; changing it gives every visitor a new identity."
    echo "# ADMIN_TOKEN: for /admin on this API, which answers from this computer only."
    echo "PROXY_SECRET=$(openssl rand -hex 32)"
    echo "VISITOR_SECRET=$(openssl rand -hex 32)"
    echo "ADMIN_TOKEN=$(openssl rand -hex 24)"
  } >"$SECRETS"
  printf '   Made %s with new secrets.\n' "$SECRETS" >&2
fi
chmod 600 "$SECRETS"

# A key given on the command line wins over .env, as with make: `SARVAM_API_KEY= deploy/serve-api.sh`
# runs without one (nothing can be spent).
key_given="${SARVAM_API_KEY+yes}" key="${SARVAM_API_KEY:-}"
set -a
# shellcheck disable=SC1091
. infra/dev.env                 # the local database addresses
[[ -f .env ]] && . ./.env       # SARVAM_API_KEY
[[ -z "$key_given" ]] || SARVAM_API_KEY="$key"
# shellcheck disable=SC1090
. "$SECRETS"                    # overrides the throwaway ADMIN_TOKEN of infra/dev.env
set +a
[[ ${#PROXY_SECRET} -ge 24 && ${#VISITOR_SECRET} -ge 24 && ${#ADMIN_TOKEN} -ge 24 ]] || die "$SECRETS is incomplete. Delete it and run this again to make a new one (then set the Worker's secret again)."

if [[ "${1:-}" == "--print-proxy-secret" ]]; then
  printf '%s' "$PROXY_SECRET"
  exit 0
fi
[[ $# -eq 0 ]] || die "Unknown option: $1"

export TRUST_PROXY=cloudflare
export PORT="${PUBLIC_API_PORT:-8090}"
export ALLOWED_ORIGINS=""        # the site and the API share one address: no other origin may call it
[[ -n "${SARVAM_API_KEY:-}" ]] || printf '\033[33m   ! No SARVAM_API_KEY in .env: sentence search, voice, translation and read-aloud will answer 503.\033[0m\n' >&2
(exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null && die "Port $PORT is already in use (is this script already running?)."

make -s up
make -s migrate 2>&1 | tail -n 1
mkdir -p .run
(cd server && go build -o ../.run/api-public ./cmd/api)
printf '   Public API on http://localhost:%s (only the Cloudflare tunnel should call it). Ctrl-C stops it.\n' "$PORT" >&2
printf '   Admin, from this computer:  curl -H "Authorization: Bearer $(grep ^ADMIN_TOKEN= %s | cut -d= -f2)" http://localhost:%s/admin/budget\n' "$SECRETS" "$PORT" >&2
exec .run/api-public
