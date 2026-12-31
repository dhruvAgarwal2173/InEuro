#!/usr/bin/env bash
# Builds the website for https://www.dhruvagarwal.in/sarvam/ineuro/ and prepares the folder the
# Cloudflare Worker serves (deploy/worker/site). It deploys nothing and contacts nothing.
#
#   CONTACT_EMAIL=you@your-domain deploy/build-site.sh   build, check, prepare
#   deploy/build-site.sh --check                          only check the prepared folder again
#
# CONTACT_EMAIL is the address printed on the site's privacy page, where a visitor writes to
# have their record deleted. The build stops without it, and with a made-up one (example.com,
# or ending in .invalid, .test, .example or .localhost). To try the build out with a made-up
# address, add ALLOW_TEST_CONTACT=1; `--check` then still refuses the folder, so run it before
# every deploy (docs/DEPLOY.md does).
#
# The site is built with three values, which the website's code honours (web/lib/paths.ts):
#   NEXT_PUBLIC_BASE_PATH=/sarvam/ineuro        every page, file and link sits under this path
#   NEXT_PUBLIC_API_URL=/sarvam/ineuro/api      the browser reaches the API on the same address
#   NEXT_PUBLIC_CONTACT_EMAIL                   from CONTACT_EMAIL
#
# The build is made in a copy of web/ (.run/site-build, or BUILD_DIR), never in web/ itself:
# `next build` and `next dev` share web/.next, so building there would break a running
# ./run.sh. You can leave ./run.sh running while this works.
set -euo pipefail
SELF="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
cd "$(dirname "$0")/.."
ROOT="$PWD"

BASE_PATH="${BASE_PATH:-/sarvam/ineuro}"
BASE_PATH="/${BASE_PATH#/}"
BASE_PATH="${BASE_PATH%/}"
BUILD_DIR="${BUILD_DIR:-$ROOT/.run/site-build}"
SITE=deploy/worker/site
# Cloudflare's limits for a Worker's static files on the free plan.
MAX_FILES=20000
MAX_FILE_MIB=25

CHECK_ONLY=0
case "${1:-}" in
  "") ;;
  --check) CHECK_ONLY=1 ;;
  -h | --help) sed -n '2,21p' "$SELF" | sed 's/^# \{0,1\}//'; exit 0 ;;
  *) echo "Unknown option: $1 (try --help)" >&2; exit 2 ;;
esac

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
note() { printf '   %s\n' "$*"; }
die() { printf '\033[31m   x %s\033[0m\n' "$*" >&2; exit 1; }

command -v node >/dev/null || die "Please install Node.js 20 or newer (it writes the headers file and runs the Worker's tests)."

# The end of a made-up address (a grep pattern): example.com and its kin, and the endings kept for tests.
MADE_UP='\(@example\.\(com\|org\|net\)\|\.\(invalid\|test\|example\|localhost\)\)'

# check <folder>: is this a complete site, built for $BASE_PATH, that Cloudflare will take?
check() {
  local out="$1" stray files big total largest
  [[ -f "$out/index.html" && -f "$out/en/index.html" && -f "$out/en/plan/index.html" && -f "$out/en/privacy/index.html" && -f "$out/404.html" ]] ||
    die "$out is not a complete build (index.html, en/index.html, en/plan/index.html, en/privacy/index.html and 404.html are expected)."
  # Every page asks for its scripts, styles and fonts under the base path.
  grep -q "\"$BASE_PATH/_next/" "$out/en/index.html" ||
    die "The built pages do not use $BASE_PATH ($out/en/index.html asks for /_next/... at the root). Was NEXT_PUBLIC_BASE_PATH lost on the way to the build?"
  # No page links to, or loads from, an address outside the base path. (Addresses of other
  # websites start with https:// and are not matched; "#..." and "tel:" are not paths.)
  stray=$(grep -rhoE --include='*.html' '(href|src|action)="/[^"]*"' "$out" | { grep -v "=\"$BASE_PATH/" || true; } | sort -u | head -n 5 || true)
  [[ -z "$stray" ]] || die "Some pages point outside $BASE_PATH, where the other site would answer: $(echo "$stray" | tr '\n' ' ')
     A link or file address written by hand needs base() from web/lib/paths.ts."
  # The address with nothing after it sends the visitor on to a language, inside the base path.
  grep -q "url=$BASE_PATH/en/" "$out/index.html" && grep -qF "location.replace(\"$BASE_PATH/\"" "$out/index.html" ||
    die "$out/index.html does not forward to $BASE_PATH/en/ (web/app/(root)/page.tsx)."
  # The product list that search falls back to when the API cannot be reached.
  [[ -f "$out/catalog/deals/eu-tariff.json" ]] && grep -q "$BASE_PATH/catalog/deals/eu-tariff.json" "$out/en/index.html" ||
    die "The home page does not load its product list from $BASE_PATH/catalog/ (web/app/[lang]/page.tsx)."
  # The browser calls the API on the same address, and shares plans with the address under the base path.
  grep -rqF "$BASE_PATH/api" "$out/_next/static" || die "The built scripts do not call $BASE_PATH/api. NEXT_PUBLIC_API_URL was not picked up by the build."
  # The privacy page names a real contact.
  if [[ -n "${ALLOW_NO_CONTACT:-}" ]]; then
    ! grep -q 'href="mailto:' "$out/en/privacy/index.html" || die "ALLOW_NO_CONTACT is set, but the privacy page prints an address."
  elif ! grep -q 'href="mailto:[^"@]\+@[^"@]\+\.[^"@]\+"' "$out/en/privacy/index.html"; then
    die "The privacy page has no contact address. Build with CONTACT_EMAIL=you@your-domain deploy/build-site.sh"
  fi
  # ...and not a made-up one. A build tried out with a test address must never be the one that goes live.
  if [[ -z "${ALLOW_TEST_CONTACT:-}" ]] && grep -qi "href=\"mailto:[^\"]*$MADE_UP\"" "$out/en/privacy/index.html"; then
    die "The privacy page's contact address is a made-up one (example.com, or ending in .invalid, .test, .example or .localhost). Build again with your own: CONTACT_EMAIL=you@your-domain deploy/build-site.sh"
  fi

  files=$(find "$out" -type f | wc -l)
  total=$(du -sm "$out" | cut -f1)
  largest=$(find "$out" -type f -printf '%s %P\n' | sort -rn | head -n 1 || true)
  big=$(find "$out" -type f -size "+${MAX_FILE_MIB}M" -printf '%P ' | head -c 300 || true)
  note "files:        $files of the $MAX_FILES Cloudflare takes"
  note "total size:   $total MiB"
  note "largest file: $(( ${largest%% *} / 1024 )) KiB of the $((MAX_FILE_MIB * 1024)) KiB a file may be (${largest#* })"
  ((files <= MAX_FILES)) || die "The build has $files files; Cloudflare's free plan takes $MAX_FILES per Worker."
  [[ -z "$big" ]] || die "Files over $MAX_FILE_MIB MiB cannot be served as static assets: $big"
}

if ((CHECK_ONLY)); then
  step "Checking $SITE"
  [[ -d "$SITE" ]] || die "$SITE does not exist yet. Build it first: CONTACT_EMAIL=you@your-domain deploy/build-site.sh"
  check "$SITE"
  [[ -f "$SITE/_headers" ]] || die "$SITE/_headers is missing. Run deploy/build-site.sh again."
  note "ok"
  exit 0
fi

command -v bun >/dev/null || die "Please install bun (https://bun.sh)."
CONTACT_EMAIL="${CONTACT_EMAIL:-}"
# ALLOW_NO_CONTACT=1 builds a site whose privacy page gives no address to write to and so does not
# offer deletion by email. The owner's choice; the record is still removed after the retention period.
[[ -n "${ALLOW_NO_CONTACT:-}" && -z "$CONTACT_EMAIL" ]] || [[ "$CONTACT_EMAIL" =~ ^[^[:space:]@\"\<\>]+@[^[:space:]@\"\<\>]+\.[^[:space:]@\"\<\>]+$ ]] ||
  die "The privacy page needs a contact address, where a visitor writes to have their record deleted. Run:
       CONTACT_EMAIL=you@your-domain deploy/build-site.sh"
# Said now, not after a build of some minutes.
if [[ -z "${ALLOW_TEST_CONTACT:-}" ]] && printf '%s\n' "$CONTACT_EMAIL" | grep -qi "$MADE_UP\$"; then
  die "CONTACT_EMAIL is a made-up address (example.com, or ending in .invalid, .test, .example or .localhost). Give your own: visitors write to it to have their record deleted.
       (To try the build out anyway: ALLOW_TEST_CONTACT=1. deploy/build-site.sh --check then still refuses that folder.)"
fi
[[ -d web/public/catalog/en ]] || die "web/public/catalog is missing. Run ./run.sh --setup once: it writes the catalogue files the site is built from."

step "Copying web/ to $BUILD_DIR"
mkdir -p "$BUILD_DIR"
[[ "$(cd "$BUILD_DIR" && pwd -P)" != "$(cd web && pwd -P)" ]] || die "BUILD_DIR must not be web/ itself."
# The copy below deletes whatever in BUILD_DIR is not in web/. So it must be empty, or an earlier copy.
[[ -z "$(ls -A "$BUILD_DIR")" || -f "$BUILD_DIR/next.config.ts" ]] ||
  die "BUILD_DIR ($BUILD_DIR) has other files in it, and this step would delete them. Give an empty folder, or leave BUILD_DIR unset."
# Everything except what a build or an install makes. node_modules and .next/cache in the copy
# are kept from the last run, so the next build is quick.
if command -v rsync >/dev/null; then
  rsync -a --delete --exclude=/node_modules --exclude=/.next --exclude=/out --exclude=/tsconfig.tsbuildinfo web/ "$BUILD_DIR/"
else
  find "$BUILD_DIR" -mindepth 1 -maxdepth 1 ! -name node_modules ! -name .next -exec rm -rf {} +
  tar -C web --exclude=./node_modules --exclude=./.next --exclude=./out --exclude=./tsconfig.tsbuildinfo -cf - . | tar -C "$BUILD_DIR" -xf -
fi
rm -rf "$BUILD_DIR/out"
# The packages: a real copy (Next.js does not follow a link out of its folder), made again only
# when bun.lock has changed. Hard links where the disk allows, so it takes seconds and no room.
lock_sum="$(cksum <web/bun.lock)"
if [[ ! -d "$BUILD_DIR/node_modules" || "$(cat "$BUILD_DIR/node_modules/.lock-sum" 2>/dev/null)" != "$lock_sum" ]]; then
  rm -rf "$BUILD_DIR/node_modules"
  if [[ -d web/node_modules ]]; then
    cp -al web/node_modules "$BUILD_DIR/node_modules" 2>/dev/null || { rm -rf "$BUILD_DIR/node_modules"; cp -a web/node_modules "$BUILD_DIR/node_modules"; }
  else
    (cd "$BUILD_DIR" && bun install --frozen-lockfile)
  fi
  echo "$lock_sum" >"$BUILD_DIR/node_modules/.lock-sum"
  note "packages copied"
fi
note "ok"

step "Building the website under $BASE_PATH"
(cd "$BUILD_DIR" && NEXT_PUBLIC_BASE_PATH="$BASE_PATH" NEXT_PUBLIC_API_URL="$BASE_PATH/api" NEXT_PUBLIC_CONTACT_EMAIL="$CONTACT_EMAIL" bun run build)

step "Checking the build"
check "$BUILD_DIR/out"

step "Preparing $SITE"
rm -rf "$SITE"
mkdir -p "$SITE"
cp -a "$BUILD_DIR/out/." "$SITE/"
node deploy/worker/scripts/write-headers.mjs "$SITE" "$BASE_PATH"
note "ok: $SITE, with $SITE/_headers"

step "Testing the Worker's routing"
(cd deploy/worker && node --test test/*.test.js >/dev/null) && note "ok" || die "The Worker's tests fail: cd deploy/worker && node --test test/*.test.js"

if printf '%s\n' "$CONTACT_EMAIL" | grep -qi "$MADE_UP\$"; then
  printf '\n\033[33m   ! A trial build: the privacy page shows the made-up address %s. Do not deploy this folder.\n     deploy/build-site.sh --check refuses it. Build again with your own address before going live.\033[0m\n' "$CONTACT_EMAIL"
else
  printf '\n   Ready. Nothing has been deployed. Next: docs/DEPLOY.md, "Commands that go live".\n'
fi
