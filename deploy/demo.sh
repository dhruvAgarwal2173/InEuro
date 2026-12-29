#!/usr/bin/env bash
# The demo in one command: this laptop serves the API to the public site through a Cloudflare Tunnel.
#
#   deploy/demo.sh                        start the database, the public API and the tunnel, wait until
#                                         they answer, and say where everything is. Ctrl-C stops what it started.
#   deploy/demo.sh --local                the same without the tunnel: nothing leaves this computer
#   deploy/demo.sh --status               what is running right now. Starts and stops nothing
#   deploy/demo.sh --check                the checks to run after going live (and once before: it notes
#                                         the existing site's title, to compare afterwards)
#   deploy/demo.sh --install-cloudflared  download Cloudflare's tunnel program to ~/.local/bin (no sudo)
#
# It never deploys anything and never changes the Cloudflare account. The commands that do are in
# docs/DEPLOY.md, "Commands that go live".
#
# It does not disturb ./run.sh: that keeps its own API on port 8080 and the website on 3000.
# Both use the same database.
set -euo pipefail
SELF="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
cd "$(dirname "$0")/.."

PORT="${PUBLIC_API_PORT:-8090}"
SECRETS="${DEPLOY_ENV:-deploy/.env}"
CONFIG="${TUNNEL_CONFIG:-deploy/tunnel/config.yml}"
PUBLIC_URL="${PUBLIC_URL:-https://www.dhruvagarwal.in/sarvam/ineuro}"
PUBLIC_URL="${PUBLIC_URL%/}"
PORTFOLIO_URL="${PORTFOLIO_URL:-https://www.dhruvagarwal.in/}"   # the existing site, which must stay as it is
LOCAL="http://localhost:$PORT"
API_LOG=.run/demo-api.log
TUNNEL_LOG=.run/demo-tunnel.log
TITLE_FILE=.run/portfolio-title.txt
export PATH="$PATH:$HOME/.local/bin"   # where --install-cloudflared puts it

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
note() { printf '   %s\n' "$*"; }
warn() { printf '\033[33m   ! %s\033[0m\n' "$*"; }
die() { printf '\033[31m   x %s\033[0m\n' "$*" >&2; exit 1; }
row() { printf '   %-14s %s\n' "$1" "$2"; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
# code <curl arguments>: the HTTP status, or 000 when nothing answered
code() { curl -s -o /dev/null -m 15 -w '%{http_code}' "$@" 2>/dev/null || true; }
# body <curl arguments>: the answer's text, or nothing
body() { curl -s -m 15 "$@" 2>/dev/null || true; }
# get <curl arguments>: one request. Leaves the status in STATUS, the answer in $TMP/body and its headers
# in $TMP/head. BLOCKED is 1 when Cloudflare's bot protection answered in place of the site: it stops or
# challenges programs that are not browsers, so the answer says nothing about the site itself.
STATUS=000 BLOCKED=0
get() {
  : >"$TMP/body" >"$TMP/head"
  STATUS="$(curl -s -m 15 -o "$TMP/body" -D "$TMP/head" -w '%{http_code}' "$@" 2>/dev/null || true)"
  BLOCKED=0
  if grep -qi '^cf-mitigated:' "$TMP/head" || { [[ "$STATUS" == 403 || "$STATUS" == 503 ]] && grep -q 'Sorry, you have been blocked\|Attention Required! | Cloudflare\|<title>Just a moment' "$TMP/body"; }; then BLOCKED=1; fi
}
says_ok() { [[ "$(head -c 2 "$TMP/body")" == ok ]]; }
header() { tr -d '\r' <"$TMP/head" | grep -i "^$1:" | head -n 1 || true; }
page_title() { tr '\n' ' ' <"$TMP/body" | grep -o '<title[^>]*>[^<]*' | head -n 1 | sed 's/<title[^>]*>//' | head -c 200 || true; }
# Is the page just fetched one of ours? Every page of the site carries the name it saves plans under.
is_ours() { grep -q 'ineuro:profile' "$TMP/body"; }
BOT_NOTE="Cloudflare's bot protection answered instead of the site: it stops programs that are not browsers (this script uses curl). Open the address in a browser to see it."

# The tunnel's public name, read from its settings file (TUNNEL_URL overrides it).
tunnel_host() { [[ -f "$CONFIG" ]] && awk '$1 == "-" && $2 == "hostname:" {print $3; exit} $1 == "hostname:" {print $2; exit}' "$CONFIG" || true; }
tunnel_url() {
  if [[ -n "${TUNNEL_URL:-}" ]]; then echo "${TUNNEL_URL%/}"; return; fi
  local host
  host="$(tunnel_host)"
  [[ -z "$host" ]] || echo "https://$host"
}
tunnel_running() { pgrep -af 'cloudflared.* tunnel ' 2>/dev/null | grep -F -- "$CONFIG" >/dev/null; }
# What cloudflared itself says, for when the tunnel cannot be tried from outside.
tunnel_connected() { tunnel_running && grep -q 'Registered tunnel connection' "$TUNNEL_LOG" 2>/dev/null; }
# Is the thing on $PORT our public API? It answers the health check, and refuses a call without the Worker's secret.
api_state() {
  [[ "$(body "$LOCAL/healthz")" == ok* ]] || { echo down; return; }
  [[ "$(code "$LOCAL/v1/settings")" == 403 ]] && echo ok || echo open
}

install_cloudflared() {
  local arch os url dest="$HOME/.local/bin/cloudflared"
  os="$(uname -s)"
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    armv7l) arch=arm ;;
    *) die "No ready-made cloudflared for $(uname -m). See https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/" ;;
  esac
  [[ "$os" == Linux ]] || die "This download is for Linux. On a Mac: brew install cloudflared"
  command -v curl >/dev/null || die "Please install curl."
  url="https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-$arch"
  step "Downloading cloudflared to $dest"
  mkdir -p "$(dirname "$dest")"
  curl -fL --progress-bar -o "$dest.part" "$url" || { rm -f "$dest.part"; die "The download failed: $url"; }
  chmod +x "$dest.part"
  "$dest.part" --version >/dev/null 2>&1 || { rm -f "$dest.part"; die "The downloaded file does not run on this computer."; }
  mv "$dest.part" "$dest"
  note "ok: $("$dest" --version | head -n 1)"
  case ":${ORIGINAL_PATH:-}:" in *":$HOME/.local/bin:"*) ;; *) note "$HOME/.local/bin is not on your PATH. This script finds cloudflared there anyway; to type it yourself, use the full path." ;; esac
}

# The three commands that are run once, by hand, because the first opens a browser to sign in.
tunnel_howto() {
  local cf=cloudflared
  command -v cloudflared >/dev/null || cf="~/.local/bin/cloudflared"
  note "The tunnel is not set up yet ($CONFIG does not exist). Once, by hand:"
  command -v cloudflared >/dev/null || note "  deploy/demo.sh --install-cloudflared"
  note "  $cf tunnel login                                              # opens a browser: choose dhruvagarwal.in"
  note "  $cf tunnel create ineuro-api                                  # prints the tunnel's id and its credentials file"
  note "  $cf tunnel route dns ineuro-api ineuro-api.dhruvagarwal.in    # the tunnel's public name"
  note "then: cp deploy/tunnel/config.yml.example $CONFIG, and put that id and file in it."
}

show_status() { # show_status <with_tunnel>
  local api tunnel="" url live keep
  api="$(api_state)"
  case "$api" in
    ok) row "Local API" "$LOCAL   answering, and refusing callers without the Worker's secret" ;;
    open) row "Local API" "$LOCAL   WRONG: it answers callers without the Worker's secret. Is ./run.sh's API on this port?" ;;
    *) row "Local API" "$LOCAL   not running" ;;
  esac
  if [[ "$1" == 1 ]]; then
    url="$(tunnel_url)"
    if [[ ! -f "$CONFIG" && -z "${TUNNEL_URL:-}" ]]; then
      row "Tunnel" "not set up ($CONFIG does not exist)"
    elif [[ -z "$url" ]]; then
      row "Tunnel" "$CONFIG names no hostname"
    else
      tunnel_running && keep="cloudflared is running" || keep="cloudflared is not running here"
      get "$url/healthz"
      if ((BLOCKED)); then tunnel="cannot be checked from outside by this script"; elif says_ok; then tunnel="answering"; else tunnel="not answering"; fi
      row "Tunnel" "$url   $tunnel ($keep)"
      ((BLOCKED)) && { tunnel_connected && row "" "cloudflared's log says it is connected to Cloudflare." || row "" "$BOT_NOTE"; }
    fi
    get "$PUBLIC_URL/api/healthz"
    if ((BLOCKED)); then
      row "Public site" "$PUBLIC_URL/   cannot be checked by this script"
      row "" "$BOT_NOTE"
    elif says_ok; then
      row "Public site" "$PUBLIC_URL/   live, and it reaches the API"
    else
      get "$PUBLIC_URL/en/"
      if is_ours; then
        row "Public site" "$PUBLIC_URL/   the pages are live, but the API is not reached (search, voice and plans say so)"
      else
        row "Public site" "$PUBLIC_URL/   not live (the Worker is not deployed: docs/DEPLOY.md, \"Commands that go live\")"
      fi
    fi
  fi
  if [[ -d deploy/worker/site ]]; then
    row "Built site" "deploy/worker/site   $(find deploy/worker/site -type f | wc -l) files, built $(date -r deploy/worker/site '+%d %b %H:%M')"
  else
    row "Built site" "not built yet (CONTACT_EMAIL=you@your-domain deploy/build-site.sh)"
  fi
  [[ -f "$SECRETS" ]] && row "Secrets" "$SECRETS (never shown)" || row "Secrets" "$SECRETS will be made on the first start"
}

# ------------------------------------------------------------------ --check
run_checks() {
  local B="$PUBLIC_URL" failed=0 unseen=0 url token title before live=0 sure=1
  ok() { printf '   \033[32mok\033[0m    %s\n' "$*"; }
  bad() { printf '   \033[31mFAIL\033[0m  %s\n' "$*"; failed=$((failed + 1)); }
  # verdict <what> <passed: 0 or 1> [detail]: for the request `get` just made
  verdict() {
    if ((BLOCKED)); then
      printf '   \033[33m??\033[0m    %s (not checked: Cloudflare stopped the request)\n' "$1"
      unseen=$((unseen + 1))
    elif [[ "$2" == 1 ]]; then ok "$1"; else bad "$1${3:+ ($3)}"; fi
  }
  status_is() { [[ "$STATUS" == "$1" ]] && echo 1 || echo 0; }
  command -v curl >/dev/null || die "Please install curl."
  mkdir -p .run

  step "The existing site"
  # Is the site live? Yes when its API or its own page answers. Not known when Cloudflare stopped the question.
  get "$B/api/healthz"
  says_ok && live=1
  if ((!live)); then
    get "$B/en/"
    if is_ours; then live=1; elif ((BLOCKED)); then sure=0; fi
  fi
  get -L "$PORTFOLIO_URL"
  title="$(page_title)"
  verdict "$PORTFOLIO_URL answers" "$(status_is 200)" "wanted 200, got $STATUS"
  if ((BLOCKED)); then
    :
  elif ((!live && !sure)); then
    note "Could not tell whether InEuro is live (Cloudflare stopped the request), so the existing site's title was neither noted nor compared: \"$title\""
  elif ((!live)); then
    # Not live yet: remember what the existing site looks like now.
    if [[ "$STATUS" == 200 && -n "$title" ]]; then
      printf '%s\n' "$title" >"$TITLE_FILE"
      note "Not live yet. Noted the existing site's title, to compare after going live: \"$title\""
    fi
    note "The checks below fail until the Worker is deployed (docs/DEPLOY.md, \"Commands that go live\")."
  elif [[ -f "$TITLE_FILE" ]]; then
    before="$(cat "$TITLE_FILE")"
    [[ "$title" == "$before" ]] && ok "its title is what it was before going live: \"$before\"" || bad "its title was \"$before\" before going live and is now \"$title\""
  else
    warn "No title was noted before going live (run --check once before deploying). It is now: \"$title\". Check that this is your own site."
  fi
  [[ "$title" != *InEuro* ]] || bad "the existing site's home page now has InEuro's title: the Worker is catching too much"

  step "The site under $B/"
  get "$B"
  verdict "the address without its final slash is sent on to the one with it" "$([[ "$STATUS" == 308 && "$(header location)" == */ ]] && echo 1 || echo 0)" "wanted 308, got $STATUS"
  get "$B/en/"
  verdict "the English home page answers" "$(status_is 200)" "wanted 200, got $STATUS"
  verdict "it is InEuro's page" "$(is_ours && echo 1 || echo 0)"
  verdict "the microphone is allowed for the site's own pages" "$([[ "$(header permissions-policy)" == *"microphone=(self)"* ]] && echo 1 || echo 0)" "no Permissions-Policy with microphone=(self)"
  get "$B/en/privacy/"
  verdict "the privacy page answers, with a contact address" "$([[ "$STATUS" == 200 ]] && grep -q 'href="mailto:' "$TMP/body" && echo 1 || echo 0)" "status $STATUS"
  # the same made-up endings deploy/build-site.sh refuses: a trial build must never be the one that is live
  if ((!BLOCKED)) && grep -qi 'href="mailto:[^"]*\(@example\.\(com\|org\|net\)\|\.\(invalid\|test\|example\|localhost\)\)"' "$TMP/body"; then
    bad "the privacy page shows a made-up contact address: a trial build is live. Build with your own address and deploy again (docs/DEPLOY.md, step 5)"
  fi
  get "$B/catalog/deals/eu-tariff.json"
  verdict "the product list that search uses without the API is there" "$(status_is 200)" "wanted 200, got $STATUS"
  get "$B/no-such-page/"
  verdict "a page that does not exist says 404" "$(status_is 404)" "wanted 404, got $STATUS"

  step "The API through the Worker"
  get "$B/api/healthz"
  verdict "health: the Worker reaches the API on this computer" "$(says_ok && echo 1 || echo 0)" "is deploy/demo.sh running, and is the Worker's PROXY_SECRET set?"
  get "$B/api/v1/settings"
  verdict "settings are readable, with the visitor budget" "$(grep -q '"budget_visitor_credits"' "$TMP/body" && echo 1 || echo 0)" "status $STATUS"
  get "$B/api/admin/settings"
  verdict "admin is never public" "$(status_is 404)" "wanted 404, got $STATUS"
  get -X POST -H 'Sec-Fetch-Site: cross-site' -H 'Content-Type: text/plain' -d '{}' "$B/api/e"
  verdict "a POST made by another website is refused" "$([[ "$STATUS" == 403 ]] && grep -q cross_site "$TMP/body" && echo 1 || echo 0)" "wanted 403 cross_site, got $STATUS"

  step "The tunnel's own address"
  url="$(tunnel_url)"
  if [[ -z "$url" ]]; then
    bad "no tunnel hostname is known ($CONFIG is missing or names none)"
  else
    get "$url/healthz"
    verdict "$url/healthz answers" "$(says_ok && echo 1 || echo 0)" "is the tunnel running?"
    get "$url/v1/settings"
    verdict "it refuses a caller without the Worker's secret" "$([[ "$STATUS" == 403 ]] && grep -q '"forbidden"' "$TMP/body" && echo 1 || echo 0)" "wanted the API's 403, got $STATUS"
    get "$url/admin/settings"
    verdict "it never passes /admin on" "$(status_is 404)" "wanted 404, got $STATUS"
  fi

  step "Admin, from this computer only"
  if [[ ! -f "$SECRETS" ]]; then
    bad "$SECRETS does not exist: the public API has never been started here"
  else
    token="$(grep '^ADMIN_TOKEN=' "$SECRETS" | cut -d= -f2-)" # used below, never shown
    get -H "Authorization: Bearer $token" "$LOCAL/admin/settings"
    if grep -q budget_visitor_credits "$TMP/body" && grep -q budget_address_daily_credits "$TMP/body" && grep -q budget_site_daily_credits "$TMP/body"; then
      ok "the three budget caps are readable at $LOCAL/admin/settings"
    else
      bad "$LOCAL/admin/settings did not list the budget caps (is deploy/demo.sh running?)"
    fi
    get -H "Authorization: Bearer $token" "$LOCAL/admin/budget"
    verdict "today's spending is readable at $LOCAL/admin/budget" "$(status_is 200)" "wanted 200, got $STATUS"
    get "$LOCAL/admin/settings"
    verdict "admin without the token is refused" "$(status_is 401)" "wanted 401, got $STATUS"
  fi

  echo
  if ((unseen)); then
    warn "$unseen check(s) could not be made. $BOT_NOTE"
    note "In a browser:  $B/  opens the site;  $B/api/healthz  says ok;  $B/api/admin/settings  says Not found;"
    note "               $PORTFOLIO_URL  is your own site, as before."
  fi
  ((failed == 0 && unseen == 0)) && { note "All checks passed."; return 0; }
  ((failed == 0)) && { note "Nothing failed, but not everything could be checked."; return 3; }
  note "$failed check(s) failed."
  return 1
}

# ------------------------------------------------------------------ options
ORIGINAL_PATH="${PATH%:"$HOME/.local/bin"}"
WITH_TUNNEL=1
case "${1:-}" in
  "") ;;
  --local) WITH_TUNNEL=0 ;;
  --status)
    step "InEuro demo: what is running"
    docker compose -f infra/docker-compose.yml ps --status running -q db 2>/dev/null | grep -q . && row "Database" "running" || row "Database" "not running (deploy/demo.sh starts it)"
    show_status 1
    exit 0
    ;;
  --check) run_checks; exit $? ;;
  --install-cloudflared) install_cloudflared; exit 0 ;;
  -h | --help) sed -n '2,16p' "$SELF" | sed 's/^# \{0,1\}//'; exit 0 ;;
  *) echo "Unknown option: $1 (try --help)" >&2; exit 2 ;;
esac
[[ $# -le 1 ]] || { echo "One option at a time (try --help)" >&2; exit 2; }

# ------------------------------------------------------------------ 1. tools
step "Checking tools"
missing=()
have() { command -v "$1" >/dev/null; }
have docker || missing+=("docker: https://docs.docker.com/engine/install/")
have go || missing+=("go: https://go.dev/dl/")
have make || missing+=("make: sudo apt install make")
have curl || missing+=("curl: sudo apt install curl")
have openssl || [[ -f "$SECRETS" ]] || missing+=("openssl (it makes the secrets on the first start): sudo apt install openssl")
if ((${#missing[@]})); then
  printf '\033[31m   x Missing:\033[0m\n' >&2
  printf '       %s\n' "${missing[@]}" >&2
  exit 1
fi
docker info >/dev/null 2>&1 || die "Docker is installed but not running. Start it and run this again."
if ((WITH_TUNNEL)) && [[ -f "$CONFIG" ]]; then
  have cloudflared || die "cloudflared is missing. Get it without sudo:  deploy/demo.sh --install-cloudflared"
  ! grep -q '<TUNNEL-UUID>\|<you>' "$CONFIG" || die "$CONFIG still has the template's <...> blanks. Put in the id and the credentials file that 'cloudflared tunnel create ineuro-api' printed."
  grep -q "localhost:$PORT\b" "$CONFIG" || warn "$CONFIG does not send requests to localhost:$PORT, where the public API listens."
  cloudflared tunnel --config "$CONFIG" ingress validate >/dev/null 2>&1 || die "cloudflared does not accept $CONFIG. See:  cloudflared tunnel --config $CONFIG ingress validate"
fi
note "ok"

mkdir -p .run
pids=()    # what this script started and must keep running
helpers=() # what it started on the side: stopped with the rest, but not watched
stop() {
  trap - INT TERM EXIT
  rm -rf "$TMP"
  ((${#pids[@]} + ${#helpers[@]})) || return 0
  printf '\n   Stopping what this script started…\n'
  for pid in "${pids[@]}" "${helpers[@]}"; do kill -- -"$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  note "Stopped. The database is still running; 'make down' stops it."
}
trap stop EXIT
trap 'stop; exit 130' INT TERM
# start <log> <command...>: in its own process group, so stopping this script stops it and nothing else
start() {
  local log="$1"
  shift
  if have setsid; then setsid "$@" >"$log" 2>&1 & else "$@" >"$log" 2>&1 & fi
  pids+=($!)
}
# wait_for <seconds> <name> <log> <pid or ""> <test command...>
wait_for() {
  local seconds="$1" name="$2" log="$3" pid="$4"
  shift 4
  for _ in $(seq 1 "$seconds"); do
    "$@" && return 0
    if [[ -n "$pid" ]] && ! kill -0 "$pid" 2>/dev/null; then
      warn "$name stopped while starting. Last lines of $log:"
      tail -n 15 "$log" | sed 's/^/     /'
      return 1
    fi
    sleep 1
  done
  warn "$name did not answer within $seconds seconds. See $log"
  return 1
}

# ------------------------------------------------------------------ 2. database and data
step "Starting the database"
make -s up
rows="$(docker compose -f infra/docker-compose.yml exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Atc "select count(*) from catalog.scheme"' 2>/dev/null || echo 0)"
[[ "${rows:-0}" != 0 ]] || die "The database has no schemes in it yet. Run ./run.sh --setup once (it loads the saved data, about a minute), then this again."
note "ok: $rows schemes"

# ------------------------------------------------------------------ 3. the public API
step "Starting the public API on port $PORT"
api_pid=""
case "$(api_state)" in
  ok) note "It is already running. This script will leave it running when it stops." ;;
  open) die "Something on port $PORT answers callers without the Worker's secret, so it is not the public API (is ./run.sh's API set to this port?). Stop it, or use another port: PUBLIC_API_PORT=8092 deploy/demo.sh" ;;
  *)
    (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null && die "Port $PORT is in use by something that is not the API. Use another: PUBLIC_API_PORT=8092 deploy/demo.sh (and the same port in $CONFIG)."
    start "$API_LOG" env PUBLIC_API_PORT="$PORT" DEPLOY_ENV="$SECRETS" deploy/serve-api.sh
    api_pid="${pids[-1]}"
    is_up() { [[ "$(body "$LOCAL/healthz")" == ok* ]]; }
    wait_for 180 "The public API" "$API_LOG" "$api_pid" is_up || exit 1
    [[ "$(api_state)" == ok ]] || die "The API on port $PORT answers callers without the Worker's secret. It must not be put behind the tunnel. See $API_LOG"
    note "ok (log: $API_LOG)"
    ;;
esac
[[ -n "$api_pid" ]] && grep -q 'No SARVAM_API_KEY' "$API_LOG" 2>/dev/null && warn "No SARVAM_API_KEY in .env: sentence search and voice will say they are not available. Typing a product name and the plan work."

# ------------------------------------------------------------------ 4. the tunnel
if ((WITH_TUNNEL)); then
  step "Starting the tunnel"
  if [[ ! -f "$CONFIG" ]]; then
    tunnel_howto
    note "Until then the API is reachable from this computer only."
  else
    url="$(tunnel_url)"
    if tunnel_running; then
      note "cloudflared is already running with $CONFIG. This script will leave it running when it stops."
    else
      start "$TUNNEL_LOG" cloudflared tunnel --config "$CONFIG" run
      # Keep the laptop awake while the tunnel is up: a sleeping laptop takes search, voice and plans off the site.
      if have systemd-inhibit; then
        setsid systemd-inhibit --what=sleep:idle:handle-lid-switch --who=InEuro --why="Serving the public demo" sleep infinity >/dev/null 2>&1 &
        helpers+=($!)
        sleep 1
        if kill -0 "${helpers[-1]}" 2>/dev/null; then
          note "The laptop is kept awake while this runs (also with the lid closed)."
        else
          warn "Could not stop this computer from going to sleep. Turn sleep off while the demo runs: a sleeping laptop takes search, voice and plans off the site."
        fi
      else
        warn "This computer may go to sleep by itself, which takes search, voice and plans off the site. Turn sleep off while the demo runs."
      fi
    fi
    # Through the tunnel from outside, or, where Cloudflare's bot protection stops this script's requests,
    # by cloudflared's own word that it is connected.
    through() { get "$url/healthz"; says_ok || { ((BLOCKED)) && tunnel_connected; }; }
    if [[ -z "$url" ]]; then
      warn "$CONFIG names no hostname, so the tunnel cannot be checked from outside."
    elif wait_for 60 "The tunnel" "$TUNNEL_LOG" "" through; then
      if ((BLOCKED)); then
        note "ok: cloudflared is connected to Cloudflare."
        note "This script could not try $url from outside. $BOT_NOTE"
      else
        get "$url/v1/settings"
        [[ "$STATUS" == 403 ]] || warn "$url/v1/settings did not answer 403: the tunnel's address should refuse everyone but the Worker."
        get "$url/admin/settings"
        [[ "$STATUS" == 404 ]] || warn "$url/admin/settings did not answer 404: /admin must never leave this computer."
        note "ok: $url reaches the API"
      fi
    else
      note "If the name does not exist yet:  cloudflared tunnel route dns ineuro-api $(tunnel_host)   (a new name can take a minute to appear)"
    fi
  fi
fi

# ------------------------------------------------------------------ 5. where everything is
step "The demo is running"
show_status "$WITH_TUNNEL"
row "Logs" "$API_LOG$( ((WITH_TUNNEL)) && [[ -f "$CONFIG" ]] && echo "   $TUNNEL_LOG")"
row "Spending" "make budget PORT=$PORT ADMIN_TOKEN=\$(grep ^ADMIN_TOKEN= $SECRETS | cut -d= -f2)"
((WITH_TUNNEL)) && row "Checks" "deploy/demo.sh --check   (in another terminal)"
if ((${#pids[@]})); then
  row "Stop" "Ctrl-C here. The database keeps running; 'make down' stops it."
  # Stay until Ctrl-C, or until something this script started stops by itself.
  while :; do
    for pid in "${pids[@]}"; do
      kill -0 "$pid" 2>/dev/null || { warn "Something this script started has stopped (see the logs above). Stopping the rest."; exit 1; }
    done
    sleep 2
  done
else
  note "Nothing was started by this script, so there is nothing for it to stop."
fi
