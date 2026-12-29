#!/usr/bin/env bash
# Builds the website for https://www.dhruvagarwal.in/sarvam/ineuro/ and prepares the folder the
# Cloudflare Worker serves (deploy/worker/site). It deploys nothing.
#
#   deploy/build-site.sh            build, check, prepare
#   deploy/build-site.sh --check    only check an existing web/out and prepare the folder again
#
# The site is built with two values, which the website's code must honour:
#   NEXT_PUBLIC_BASE_PATH=/sarvam/ineuro        every page, file and link sits under this path
#   NEXT_PUBLIC_API_URL=/sarvam/ineuro/api      the browser reaches the API on the same address
#
# It refuses to run while this project's development website (`./run.sh`, `make web`) is running.
# `next build` and `next dev` share web/.next and web/out: building underneath a running
# development server can leave it serving half-replaced files until it is restarted, and that
# server was started without the two values above. Stop it first (Ctrl-C in ./run.sh), build,
# then start it again. FORCE=1 skips this check.
set -euo pipefail
SELF="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
cd "$(dirname "$0")/.."

BASE_PATH="${BASE_PATH:-/sarvam/ineuro}"
SITE=deploy/worker/site
CHECK_ONLY=0
case "${1:-}" in
  "") ;;
  --check) CHECK_ONLY=1 ;;
  --is-dev-running) : ;; # handled below, after the functions
  -h | --help) sed -n '2,16p' "$SELF" | sed 's/^# \{0,1\}//'; exit 0 ;;
  *) echo "Unknown option: $1 (try --help)" >&2; exit 2 ;;
esac

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
note() { printf '   %s\n' "$*"; }
die() { printf '\033[31m   x %s\033[0m\n' "$*" >&2; exit 1; }

# dev_server prints something when this project's development website is running.
dev_server() {
  local web_dir pid cwd
  web_dir="$(cd web && pwd -P)"
  if [[ -d /proc/self ]]; then
    for pid in $(pgrep -f next 2>/dev/null || true); do
      cwd="$(readlink "/proc/$pid/cwd" 2>/dev/null || true)"
      if [[ "$cwd" == "$web_dir" ]] && tr '\0' ' ' <"/proc/$pid/cmdline" 2>/dev/null | grep -Eq 'next(-server| dev)'; then
        echo "process $pid"
        return
      fi
    done
  elif (exec 3<>/dev/tcp/127.0.0.1/3000) 2>/dev/null; then
    echo "something is listening on port 3000" # no /proc here to look closer
  fi
}

if [[ "${1:-}" == "--is-dev-running" ]]; then # prints what the build would refuse over, and stops
  dev_server
  exit 0
fi

command -v node >/dev/null || die "Please install Node.js 20 or newer (it writes the headers file and runs the Worker's tests)."

if ((!CHECK_ONLY)); then
  command -v bun >/dev/null || die "Please install bun."
  # Is a development server of THIS project running? (a Next.js process whose folder is web/)
  if [[ "${FORCE:-0}" != 1 ]]; then
    dev_pid="$(dev_server)"
    [[ -z "$dev_pid" ]] || die "The development website is running from web/ ($dev_pid). It shares web/.next and web/out with the build. Stop it (Ctrl-C in ./run.sh, or stop 'make web'), run this again, then start it again. FORCE=1 builds anyway."
  fi
  [[ -d web/public/catalog/en ]] || die "web/public/catalog is missing. Run ./run.sh --setup once: it writes the catalogue files the site is built from."
  [[ -d web/node_modules ]] || (cd web && bun install)

  step "Building the website under $BASE_PATH"
  (cd web && NEXT_PUBLIC_BASE_PATH="$BASE_PATH" NEXT_PUBLIC_API_URL="$BASE_PATH/api" bun run build)
fi

step "Checking the build"
[[ -f web/out/index.html && -f web/out/en/index.html && -f web/out/404.html ]] || die "web/out is not a complete build (index.html, en/index.html and 404.html are expected)."
# The pages must ask for their files under the base path, or they will load nothing there.
if ! grep -q "\"$BASE_PATH/_next/" web/out/en/index.html; then
  die "The built pages do not use $BASE_PATH (web/out/en/index.html asks for /_next/... at the root). The website does not support a base path yet: next.config.ts needs basePath from NEXT_PUBLIC_BASE_PATH, and links, catalogue fetches and the language redirect need the prefix. See docs/DEPLOY.md, 'What the Worker expects from the website build'."
fi
grep -rq "$BASE_PATH/api" web/out/_next/static || die "The built scripts do not call $BASE_PATH/api. NEXT_PUBLIC_API_URL was not picked up by the build."
files=$(find web/out -type f | wc -l)
big=$(find web/out -type f -size +25M | head -n 3)
((files <= 20000)) || die "The build has $files files; Cloudflare's free plan takes 20,000 per Worker."
[[ -z "$big" ]] || die "Files over 25 MiB cannot be served as static assets: $big"
note "ok: $files files"

step "Preparing $SITE"
rm -rf "$SITE"
mkdir -p "$SITE"
cp -a web/out/. "$SITE/"
node deploy/worker/scripts/write-headers.mjs "$SITE" "$BASE_PATH"
note "ok: $(du -sh "$SITE" | cut -f1), with $SITE/_headers"

step "Testing the Worker's routing"
(cd deploy/worker && node --test test/*.test.js >/dev/null) && note "ok" || die "The Worker's tests fail: cd deploy/worker && node --test test/*.test.js"

printf '\n   Ready. Nothing has been deployed. Next: docs/DEPLOY.md, step "Deploy the Worker".\n'
