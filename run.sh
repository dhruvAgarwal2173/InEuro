#!/usr/bin/env bash
# Starts InEuro on this machine, from nothing: database, data, API and website.
#
#   ./run.sh            set up whatever is missing, then start the API and the website
#   ./run.sh --refresh  also download the official data again (tariff schedule, RoDTEP list)
#   ./run.sh --setup    set up only; do not start the API or the website
#   ./run.sh --spend    also send product descriptions to the language service (paid credits),
#                       which turns on product search by meaning
#   ./run.sh --lan      also let phones and computers on the same Wi-Fi open the app
#
# It asks no questions. Nothing here spends language-service credits unless you pass --spend.
# Translation is never run by this script (see `make translate` and `make translate-catalog`).
# A first run loads the data from infra/snapshot/catalog.sql.gz, so nothing has to be downloaded.
#
# Safe to run again: steps whose result is already there are skipped.
# Stop with Ctrl-C. The database keeps running; `make down` stops it.
set -euo pipefail
cd "$(dirname "$0")"

REFRESH=0
START=1
SPEND=0
LAN=0
for arg in "$@"; do
  case "$arg" in
    --refresh) REFRESH=1 ;;
    --setup) START=0 ;;
    --spend) SPEND=1 ;;
    --lan) LAN=1 ;;
    -h | --help) sed -n '2,17p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "Unknown option: $arg (try --help)" >&2; exit 2 ;;
  esac
done

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
note() { printf '   %s\n' "$*"; }
warn() { printf '\033[33m   ! %s\033[0m\n' "$*"; }
die() { printf '\033[31m   x %s\033[0m\n' "$*" >&2; exit 1; }

# ---------------------------------------------------------------- 1. tools
step "Checking tools"
missing=()
for tool in docker go bun make; do command -v "$tool" >/dev/null || missing+=("$tool"); done
((${#missing[@]} == 0)) || die "Please install: ${missing[*]}"
docker info >/dev/null 2>&1 || die "Docker is installed but not running. Start it and run this again."
HAVE_PDFTOTEXT=1
command -v pdftotext >/dev/null || HAVE_PDFTOTEXT=0 # only needed to read the official PDFs again
note "ok"

# ---------------------------------------------------------------- 2. the language-service key
# The key is only ever read by the programs that need it. It is never printed.
HAVE_KEY=0
if [[ -f .env ]] && grep -Eq '^SARVAM_API_KEY=.+' .env; then
  HAVE_KEY=1
else
  [[ -f .env ]] || printf 'SARVAM_API_KEY=\n' >.env
  warn "No SARVAM_API_KEY in .env. The site and its guides will run, but the business search,"
  warn "voice input, translated answers and read-aloud will not. Paste your key into .env and run again."
fi

# ---------------------------------------------------------------- 3. database
step "Starting the database"
make -s up
make -s migrate 2>&1 | tail -n 1

count() { # count <table>: rows in a catalogue table
  docker compose -f infra/docker-compose.yml exec -T db sh -c \
    "psql -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -Atc 'select count(*) from catalog.$1'" 2>/dev/null || echo 0
}

# ---------------------------------------------------------------- 4. data
SNAPSHOT=infra/snapshot/catalog.sql.gz
if ((!REFRESH)) && [[ -f "$SNAPSHOT" && "$(count scheme)" == 0 ]]; then
  step "Loading the saved data (schemes, tariff lines, products, trade figures)"
  infra/snapshot.sh restore && note "ok" || warn "Could not load $SNAPSHOT. The data will be downloaded from the official sites instead."
fi

step "Loading schemes and guides"
make -s seed 2>&1 | tail -n 1

if ((HAVE_PDFTOTEXT)); then
  if ((REFRESH)) || [[ "$(count rodtep_rate)" == 0 ]]; then
    step "Downloading the RoDTEP product list (Appendix 4R)"
    make -s lookups 2>&1 | tail -n 3 || warn "Could not load the RoDTEP list. The rest of the app still works; try again later with --refresh."
  else
    note "RoDTEP product list already loaded ($(count rodtep_rate) rates)"
  fi
  if ((REFRESH)) || [[ "$(count deal_tariff)" == 0 ]]; then
    step "Downloading the EU deal's tariff schedule and the EU's import figures"
    make -s deal-tariff 2>&1 | tail -n 2 || warn "Could not load the EU tariff schedule. The rest of the app still works; try again later with --refresh."
  else
    note "EU tariff schedule already loaded ($(count deal_tariff) lines)"
  fi
elif ((REFRESH)) || [[ "$(count rodtep_rate)" == 0 || "$(count deal_tariff)" == 0 ]]; then
  warn "pdftotext not found (package poppler-utils), so the official PDFs cannot be read: the RoDTEP list and the EU tariff schedule were not refreshed."
fi

# Building the product table can send each new or changed product description to the language
# service to be embedded, which is charged (a first run sends about 12,600). Only with --spend.
EMBED=(SARVAM_API_KEY=)
if ((HAVE_KEY && SPEND)); then
  EMBED=()
  warn "--spend: new or changed product descriptions are sent to the language service. This uses paid credits."
elif [[ "$(count "product where embedding is not null")" == 0 ]]; then
  note "Product search works by product code, trade name and words. Search by meaning is off until"
  note "you run ./run.sh --spend, which sends the product descriptions to the language service (paid)."
fi

if ((REFRESH)) || [[ "$(count tariff_line)" == 0 ]]; then
  step "Downloading India's tariff schedule from DGFT (about a minute) and building the product table"
  make -s tariff "${EMBED[@]}" 2>&1 | tail -n 3 || warn "Tariff download or product build did not finish. Scheme pages still work; product search may not. Try again with --refresh."
else
  step "Building the product table"
  make -s products "${EMBED[@]}" 2>&1 | tail -n 2 || warn "Product build did not finish (if the message above says 'No credits', the language-service account needs credits)."
fi

step "Writing the catalogue files the website is built from"
make -s export 2>&1 | grep -E "exported|WARN|ERROR" || true

# ---------------------------------------------------------------- 5. website dependencies
if [[ ! -d web/node_modules ]]; then
  step "Installing website dependencies"
  (cd web && bun install)
fi

if ((!START)); then
  step "Set up. Start the app with ./run.sh"
  exit 0
fi

# ---------------------------------------------------------------- 6. start
in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
for port in 8080 3000; do
  if in_use "$port"; then
    die "Port $port is already in use, probably by an earlier 'make api' or 'make web'. Stop that first, then run this again."
  fi
done

LAN_URL=""
if ((LAN)); then
  # this computer's address on the network it uses to reach the internet (the Wi-Fi)
  LAN_HOST="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n1)"
  [[ -n "$LAN_HOST" ]] || die "Could not find this computer's address on the network. Is the Wi-Fi connected?"
  LAN_URL="$LAN_HOST:3000"
  # With LAN_HOST set, the website's own server answers on localhost only, and `make lan` answers
  # on the Wi-Fi address: one address for the phone, over https so that the microphone is offered.
  export LAN_HOST
fi

step "Starting the API and the website"
mkdir -p .run
pids=()
stop() {
  trap - INT TERM EXIT
  printf '\n   Stopping…\n'
  for pid in "${pids[@]}"; do kill -- -"$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  note "Stopped. The database is still running; 'make down' stops it."
}
trap stop INT TERM EXIT

# Each runs in its own process group, so stopping this script stops what it started and nothing else.
setsid make -s api >.run/api.log 2>&1 &
pids+=($!)
setsid make -s web >.run/web.log 2>&1 &
pids+=($!)

ready() { # ready <url> <name> <log>
  for _ in $(seq 1 90); do
    curl -fsS -o /dev/null "$1" 2>/dev/null && return 0
    for pid in "${pids[@]}"; do kill -0 "$pid" 2>/dev/null || { warn "$2 stopped while starting. Last lines of $3:"; tail -n 15 "$3" | sed 's/^/     /'; return 1; }; done
    sleep 1
  done
  warn "$2 did not answer within 90 seconds. See $3"
  return 1
}
ready http://localhost:8080/healthz "The API" .run/api.log || exit 1
ready http://localhost:3000/en/ "The website" .run/web.log || exit 1

if ((LAN)); then
  setsid make -s lan >.run/lan.log 2>&1 &
  pids+=($!)
fi

# The watcher looks for changes on the official sites every INGEST_EVERY (infra/dev.env, two days).
# The site works without it, so it starts last and a failure here does not stop the app.
setsid make -s watch >.run/watch.log 2>&1 &
pids+=($!)

step "InEuro is running"
if ((LAN)); then
  printf '\n\033[1m   Website        http://localhost:3000\033[0m   (this computer)\n'
  printf '\033[1m   On the Wi-Fi   %s\033[0m   (phones and other computers on the same network)\n' "$LAN_URL"
  note "The phone is moved to https by itself, so the microphone works there. The first time it"
  note "warns that the connection is not private: choose Advanced, then Proceed."
  note "If another device cannot connect, allow the port in this computer's firewall:"
  note "                sudo ufw allow 3000/tcp"
else
  printf '\n\033[1m   Website  http://localhost:3000\033[0m\n'
fi
note "API      http://localhost:8080"
note "Watcher  checks official sites for changes on its schedule (INGEST_EVERY in infra/dev.env)"
note "Logs     .run/api.log  .run/web.log  .run/watch.log"
((HAVE_KEY)) || warn "Running without a language-service key: search and voice are off."
note "Press Ctrl-C to stop."
wait
