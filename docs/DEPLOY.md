# Deploy

The site goes live at **https://www.dhruvagarwal.in/sarvam/ineuro/**, a path on the existing site. Nothing else on `www.dhruvagarwal.in` changes.

```
browser ── https://www.dhruvagarwal.in/sarvam/ineuro/…
              │
        Cloudflare Worker "ineuro"                      deploy/worker
              ├─ pages and files  → static assets (deploy/worker/site), no Worker code runs
              └─ /sarvam/ineuro/api/*  → API_ORIGIN, prefix removed, only /healthz /e /v1/*
                        │
        demo:  Cloudflare Tunnel → this laptop :8090 (deploy/demo.sh)      → PostgreSQL in Docker
        later: https://ineuro-api.fly.dev (Fly.io, Singapore)              → Neon (Singapore)
```

The browser sees one address, so there is no CORS and the microphone works (https). Moving the API from the laptop to Fly.io is one line: `API_ORIGIN` in `deploy/worker/wrangler.jsonc`.

## Demo: laptop + tunnel

You need the Cloudflare account that holds `dhruvagarwal.in`, and on the laptop Docker, Go, Bun, Node 20+, make and curl (the same as [SETUP.md](SETUP.md)). `./run.sh --setup` must have run here once, so the database has its data.

Three scripts do the work. None of them deploys anything or changes the Cloudflare account:

| Script | What it does |
|---|---|
| `deploy/demo.sh` | Starts the database, the public API on port 8090 and the tunnel; waits until they answer; says where everything is; keeps the laptop awake; Ctrl-C stops what it started. `--local` leaves the tunnel out, `--status` only looks, `--check` runs the checks below, `--install-cloudflared` downloads Cloudflare's tunnel program to `~/.local/bin` without sudo |
| `deploy/build-site.sh` | Builds the website under `/sarvam/ineuro` in a copy of `web/` (so `./run.sh` can stay running), checks it, and puts it in `deploy/worker/site`. Prints the file count and size against Cloudflare's limits |
| `deploy/serve-api.sh` | The public API alone. `demo.sh` runs it; you do not need to |

### Before going live (changes nothing outside this computer)

```
deploy/demo.sh --check                                   # notes the existing site's title, to compare afterwards. Everything else fails: nothing is live yet
CONTACT_EMAIL=you@your-domain deploy/build-site.sh       # the address goes on the privacy page: where a visitor writes to have their record deleted
deploy/demo.sh --local                                   # optional: the database and the public API only, to see them start. Ctrl-C stops it
```

The first start writes `deploy/.env` with three random secrets (never committed, never shown). An API with `TRUST_PROXY` set refuses to start unless `PROXY_SECRET`, `VISITOR_SECRET` and `ADMIN_TOKEN` are all set, at least 24 characters, not a repeated pattern, and the first two different; the script takes care of this.

### Commands that go live

These are the only commands that touch the Cloudflare account. Run them in this order, from the project folder. 1 to 3 are once only.

1. `cloudflared tunnel login`. Opens a browser: choose `dhruvagarwal.in`. (No `cloudflared`? `deploy/demo.sh --install-cloudflared` first; it lands in `~/.local/bin`.)
2. `cloudflared tunnel create ineuro-api`. Prints the tunnel's id and the path of its credentials file. Then `cp deploy/tunnel/config.yml.example deploy/tunnel/config.yml` and put both in it.
3. `cloudflared tunnel route dns ineuro-api ineuro-api.dhruvagarwal.in`. Makes the tunnel's public name.
4. `deploy/demo.sh`. Starts the API and connects the tunnel. Leave it running; the rest goes in a second terminal.
5. `deploy/build-site.sh --check && cd deploy/worker && bunx wrangler@latest deploy`. Puts the Worker and the built site on `www.dhruvagarwal.in/sarvam/ineuro`. The check comes first every time: it stops here if `deploy/worker/site` is missing, incomplete, or was built with a made-up contact address. (`bunx wrangler@latest login` first if it asks; Wrangler must be 4.148.0 or newer.)
6. `../serve-api.sh --print-proxy-secret | bunx wrangler@latest secret put PROXY_SECRET`. Gives the Worker the secret the API expects. It is piped, never shown. Then `cd ../..`.
7. `deploy/demo.sh --check`. Changes nothing; it is the proof. See below.

Between steps 5 and 6 the pages are up, but the Worker has no secret yet and answers every API call with 500 `worker_misconfigured`: sentence search, voice and the plan say they cannot be reached, and product search uses the published list. (That answer is covered by the Worker's tests; the pages were not tried against it.)

To try a build out before you have an address to print, `ALLOW_TEST_CONTACT=1 CONTACT_EMAIL=trial@ineuro.invalid deploy/build-site.sh` makes one, says it is a trial, and `deploy/build-site.sh --check` (the first half of step 5) refuses it. Never run `wrangler deploy` without that check in front: Wrangler uploads whatever is in `deploy/worker/site`.

### Check

`deploy/demo.sh --check` asks, and says ok or FAIL for each:

- the existing site at `https://www.dhruvagarwal.in/` still answers, with the title it had before;
- `/sarvam/ineuro` is sent on to `/sarvam/ineuro/`; `/sarvam/ineuro/en/` is InEuro's page and allows the microphone; the privacy page is there and its contact address is not a made-up one; the product list is there; a page that does not exist says 404;
- through the Worker: the API's health check says ok, the settings carry the visitor budget, `/api/admin/…` says 404, and a POST made by another website is refused;
- the tunnel's own address answers the health check, refuses a caller without the secret (403) and never passes `/admin` on (404);
- from this computer, with the admin token: the three budget caps and today's spending are readable.

**Cloudflare's bot protection may answer instead of the site.** On 29 Dec 2026 `www.dhruvagarwal.in` answered a plain `curl` from this laptop with Cloudflare's "you have been blocked" page (403), and a `curl` that named itself a browser with a challenge. The script recognises both and marks those checks `??` (not checked) instead of failing them. Then check in a browser, where it matters anyway:

| Open | You should see |
|---|---|
| `https://www.dhruvagarwal.in/sarvam/ineuro/` | InEuro, in English or the language last chosen |
| `https://www.dhruvagarwal.in/sarvam/ineuro/api/healthz` | `ok` |
| `https://www.dhruvagarwal.in/sarvam/ineuro/api/admin/settings` | `Not found.` |
| `https://www.dhruvagarwal.in/` | your own site, as before |

Then on a phone: open the site, type a product and pick it, open a plan, try the microphone.

**If the pages work but `/api/healthz` shows a Cloudflare block or challenge page**, the same protection is stopping the Worker's own call to `ineuro-api.dhruvagarwal.in`. That could not be tried before deploying. The settings to look at are under Security in the Cloudflare dashboard for `dhruvagarwal.in` (Bot Fight Mode, and any rule that blocks or challenges all traffic); the tunnel's hostname needs to be let through.

### What must stay running

| What | How | If it stops |
|---|---|---|
| The laptop, awake and online | `deploy/demo.sh` keeps it awake while it runs, lid closed too (`systemd-inhibit`); it says so if it cannot | pages still load; search, voice and plans show "not running right now" |
| PostgreSQL | Docker; `deploy/demo.sh` starts it | same |
| The public API | `deploy/demo.sh` (it runs `deploy/serve-api.sh`) | same |
| The tunnel | `deploy/demo.sh` (it runs `cloudflared tunnel --config deploy/tunnel/config.yml run`) | same |

`deploy/demo.sh --status` says which of these are up. If something it started stops by itself, it stops the rest and says so: start it again.

`./run.sh` is not needed for the public site. The Worker and the pages need nothing from the laptop.

### The spending budget

Every call to Sarvam is estimated, checked against three caps before it is made, and written to a ledger. A visitor is a browser, known by a signed cookie.

| Setting | Default | Counts |
|---|---|---|
| `budget_visitor_credits` | 5 | one browser, in total (over the retention period, 90 days) |
| `budget_address_daily_credits` | 50 | one network address, per day (India time) |
| `budget_site_daily_credits` | 200 | the whole site, per day |

1 credit = ₹1. `0` turns a cap off. A change takes effect within 15 seconds, no restart.

```
T=$(grep ^ADMIN_TOKEN= deploy/.env | cut -d= -f2)
A=http://localhost:8090/admin

curl -s -H "Authorization: Bearer $T" $A/budget                 # caps, prices, today's totals; nobody is named
curl -s -H "Authorization: Bearer $T" "$A/budget?day=2026-12-30"
curl -s -H "Authorization: Bearer $T" $A/settings               # every setting with its limits
curl -s -X PUT -H "Authorization: Bearer $T" -H 'Content-Type: application/json' \
     -d '{"value": 10}' $A/settings/budget_visitor_credits      # raise a cap
```

What ₹5 buys one visitor, at the prices in `server/internal/budget/prices.go`:

| Use | Estimated cost | ₹5 covers |
|---|---|---|
| Voice, one recording (up to 30 s) | up to ₹0.25 | 20 or more |
| Sentence search, answer in English | about ₹0.05 to ₹0.15 | dozens |
| Sentence search, answer also in the visitor's language | ₹1 to ₹3 the first time those words are translated | 2 to 4 |
| Read-aloud of one answer (up to 900 characters) | up to ₹2.70 | 2 long answers |

**Translation and read-aloud are the expensive ones** (₹2 and ₹3 per 1,000 characters). If visitors run out too soon, raise `budget_visitor_credits`; the site-wide cap still bounds the bill. Translations are remembered while the API runs, so the same scheme text is paid for once, by whoever asks first. The prices are settings too (`price_*`), in thousandths of a credit.

The admin routes answer only on the laptop (`localhost:8090`). They are blocked in the Worker, in the tunnel and in the API.

### Visitor data

Kept for 90 days (`visitor_retention_days`), then removed by the API itself every six hours. What is kept and why: [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md).

**The API removes old data only while it runs.** The privacy page promises 90 days, so once the demo is over either start `deploy/demo.sh --local` now and then (it applies the retention period a minute after it starts), or delete what is held: `DELETE /admin/visitors?addr=…` for one visitor, or empty `usage.visitor`, `usage.ledger` and `analytics.event` in the database.

**`wrangler tail` shows visitors' addresses.** `bunx wrangler@latest tail ineuro` prints every API request as it happens, with the visitor's network address and the whole address line (a typed product name included). It is the right tool for finding a fault; stop it afterwards and do not keep its output in a file (`.run/` is not committed, but a file there is still a record the privacy page does not mention).

```
curl -s -H "Authorization: Bearer $T" "$A/visitors/export?visitor=<id>"      # everything about one visitor
curl -s -H "Authorization: Bearer $T" "$A/visitors/export?addr=203.0.113.7"  # or by address
curl -s -X DELETE -H "Authorization: Bearer $T" "$A/visitors?visitor=<id>"   # delete it
curl -s -X POST   -H "Authorization: Bearer $T" $A/visitors/purge            # apply the retention period now
curl -s -X PUT -H "Authorization: Bearer $T" -H 'Content-Type: application/json' \
     -d '{"value": 2}' $A/settings/analytics_visitor_data      # 2: analytics names a visitor only after consent; 0: never
```

A visitor finds their own id at `/sarvam/ineuro/api/v1/privacy/me`.

### Take it down

```
cd deploy/worker && bunx wrangler@latest delete      # removes the Worker and its two routes; the path returns to the existing site
```
Then Ctrl-C `deploy/demo.sh`. To remove the tunnel for good: `cloudflared tunnel delete ineuro-api`, and delete the `ineuro-api` DNS record in the Cloudflare dashboard.

### Rollback

- **A bad Worker or site deploy:** `cd deploy/worker && bunx wrangler@latest rollback` returns to the previous version (site files included).
- **A bad API build:** `git checkout <good commit>`, then restart `deploy/demo.sh`.
- **The database:** migration 0017 only adds (a `usage` schema, four columns on `analytics.event`). An older API runs unchanged against it.
- **The budget blocks real users:** raise a cap or set it to `0` (commands above). No restart.

## Later: Fly.io + Neon

For when the link must stay up without the laptop. About $0 a month on both free plans (Fly needs a card); see the notes in `deploy/fly/fly.toml`.

Neither has an India region today: both go in Singapore, which adds roughly 60 to 90 ms per API call from India. **Visitor data would then be stored in Singapore**; see the lawyer's list in [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md).

1. **Neon:** create a project in `aws-ap-southeast-1` (Singapore). Copy the owner's connection string for the **direct** host (not `-pooler`), with `sslmode=require`:
   ```
   OWNER='postgresql://neondb_owner:…@ep-….ap-southeast-1.aws.neon.tech/neondb?sslmode=require'
   ```

2. **Tables:**
   ```
   make migrate MIGRATE_DATABASE_URL="$OWNER"
   ```

3. **The two service logins.** `infra/db/init.sql` is for the local Docker database only: a managed database never runs it, and Neon refuses its passwords. Use this instead:
   ```
   API_PW=$(openssl rand -base64 48 | tr -dc 'A-Za-z0-9' | head -c 32)
   INGEST_PW=$(openssl rand -base64 48 | tr -dc 'A-Za-z0-9' | head -c 32)
   docker compose -f infra/docker-compose.yml exec -T db \
     psql "$OWNER" -v ON_ERROR_STOP=1 -v api_password="$API_PW" -v ingest_password="$INGEST_PW" -f - < deploy/fly/neon-logins.sql
   HOST=${OWNER#*@}
   API_URL="postgresql://api_user:$API_PW@$HOST"
   INGEST_URL="postgresql://ingest_user:$INGEST_PW@$HOST"
   ```

4. **Data** (schemes, tariff lines, products, trade figures; about 3 MB):
   ```
   deploy/fly/load-snapshot.sh "$OWNER"
   ```
   Not `infra/snapshot.sh restore`: that needs a superuser. Product vectors are not in the file; search by meaning stays off until `make products INGEST_DATABASE_URL="$INGEST_URL"` (paid).

5. **Fly:** one always-on machine in Singapore.
   ```
   fly auth login
   fly apps create ineuro-api
   { cat deploy/.env | grep -E '^(PROXY_SECRET|VISITOR_SECRET|ADMIN_TOKEN)='; grep '^SARVAM_API_KEY=' .env; echo "API_DATABASE_URL=$API_URL"; } \
     | fly secrets import -a ineuro-api
   fly deploy . --config deploy/fly/fly.toml --dockerfile infra/Dockerfile --build-target api
   fly scale count 1 -a ineuro-api
   curl -s https://ineuro-api.fly.dev/livez        # ok
   ```
   Reusing `deploy/.env` keeps visitors' cookies valid across the move (what they spent so far stays in the laptop's database). If the name `ineuro-api` is taken on Fly, pick another and use it in `fly.toml` and in `API_ORIGIN`.

6. **Point the Worker at it:** in `deploy/worker/wrangler.jsonc` set `"API_ORIGIN": "https://ineuro-api.fly.dev"`, then `cd deploy/worker && bunx wrangler@latest deploy`. Check as above (`deploy/demo.sh --check`; its tunnel and admin lines no longer apply), then stop `deploy/demo.sh`.

   **Change the privacy page first.** It says the record is "kept in a database on our own computer, in India" (`privacy.where` in `web/dictionaries/en.ts`). On Fly.io and Neon that is no longer true: name them and Singapore there, and build the site again.

7. **Admin on Fly** goes through a private tunnel to the machine, never the public address:
   ```
   fly proxy 8090:8080 -a ineuro-api       # then use http://localhost:8090/admin/… as above
   ```

Notes:
- Keep **one** machine. The budget holds what running requests have reserved in memory, which is exact for a single API.
- The API connects with a small pool: use Neon's direct host. The pooled host (`-pooler`) is not needed.
- Neon's free compute sleeps after 5 idle minutes; the first request after that waits for it to wake. Fly's health check uses `/livez`, which does not touch the database, so it does not keep Neon awake (that would use more than the free hours).
- The data worker (`make watch`) is not hosted. Run `make ingest INGEST_DATABASE_URL="$INGEST_URL"` from the laptop when the catalogue should be refreshed.
- Existing visitor data on the laptop is not moved. To move it, dump the `usage` schema and `analytics.event` yourself; they hold personal data.

## How the website fits

### What the Worker expects from the website build

| | |
|---|---|
| Output | a static export with `trailingSlash: true`, copied to `deploy/worker/site` by `deploy/build-site.sh` |
| `NEXT_PUBLIC_BASE_PATH=/sarvam/ineuro` | `web/next.config.ts` uses it as `basePath`, so every page, script, font, icon and `next/link` sits under it |
| `NEXT_PUBLIC_API_URL=/sarvam/ineuro/api` | read by `web/lib/api.ts` |
| `NEXT_PUBLIC_CONTACT_EMAIL` | printed on the privacy page; `build-site.sh` takes it from `CONTACT_EMAIL` and stops without it, or with a made-up one (`example.com`, or ending in `.invalid`, `.test`, `.example`, `.localhost`). `ALLOW_TEST_CONTACT=1` lets a trial build through; `--check` still refuses that folder |
| `NEXT_PUBLIC_SITE_URL` (optional) | the address the site is on, without the path. Unset, it is `https://www.dhruvagarwal.in`. Only the link preview uses it (`web/lib/preview.ts`): the name, the tagline and `web/public/og.png`, which chat apps read as whole addresses |
| Addresses written by hand | go through `base()` in `web/lib/paths.ts`: the first page's forward to a language, the language menu's links, the catalogue files that search falls back to, the plan's address to share, "Back to my plan". `inside()` reads `location.pathname` back as a path of the site |
| Unset (local development) | everything is at `/`, as before |

`deploy/build-site.sh` fails the build if any page links to or loads from an address outside the base path. `deploy/build-site.sh --check` checks `deploy/worker/site` again.

**Storage.** On the public address the site shares `localStorage` and `sessionStorage` with the rest of `www.dhruvagarwal.in`, so its keys carry a prefix: `ineuro:profile`, `ineuro:lang`, `ineuro:notice`, `ineuro:journey`. A plan saved on a developer's machine under the old plain `profile` key is copied across the first time; under a base path a plain key is never read, because there it belongs to the other site.

The Worker passes only the `ineuro_vid` cookie on to the API; the rest of `www.dhruvagarwal.in`'s cookies never leave Cloudflare.

On the public site the page and the API share an address, so `fetch` sends the visitor cookie by itself. Locally (page on :3000, API on :8080) it does not, unless a call adds `credentials: "include"`; without it each paid call locally is a new visitor, which only matters when testing the budget.

### When the budget is used up: HTTP 402

The four paid routes (`POST /v1/intake`, `/v1/intake/voice`, `/v1/intake/translate`, `/v1/intake/speak`) answer:

```
HTTP/1.1 402 Payment Required
Content-Type: application/json
Retry-After: 23580                     (only for "address" and "site")

{"error":{"code":"budget_exhausted",
          "scope":"visitor",
          "message":"This browser has used up its allowance for voice, sentence search, translation and read-aloud. Typing a product name still works.",
          "retry_at":null}}
```

| Field | Values |
|---|---|
| `error.code` | always `budget_exhausted` |
| `error.scope` | `visitor` (this browser's own allowance), `address` (their network's allowance for today), `site` (the whole site's allowance for today) |
| `error.message` | plain English, for anyone calling the API directly. The website does not show it: it has its own wording for each `scope` |
| `error.retry_at` | RFC 3339 time the allowance starts again (the next midnight in India) for `address` and `site`; `null` for `visitor` |

**What the website does with it.** The site calls two paid routes, `/v1/intake` (a sentence) and `/v1/intake/voice`. On a 402 the flow takes the same row as any failure (rows 15 and 55 of [FLOW.md](FLOW.md)) with a `problem` of `spent_visitor`, `spent_address` or `spent_site`, and the page says so where the person is looking: under the product box, or beside the spoken question. For example: "You have reached this browser's limit for voice and sentence search. Type one or two words and pick your product from the list." Nothing is sent again by itself, and typing a product name, the plan and every other page work as before. The words are in `web/dictionaries/en.ts` under `intake.spent` (English only for now).

A voice clip is charged by its size, because compressed audio does not say how long it is: it is counted at 24 kbit/s, up to 30 seconds (₹0.245). A browser's recorder left at its default (often 64 to 128 kbit/s) therefore has almost every clip counted as the full 30 seconds. Creating the recorder with `audioBitsPerSecond: 24000` in `web/lib/recorder.ts` would make the count close to the real length and the upload a quarter of the size; it is not done, because it has to be tried against the real speech service first.

The lookup (`GET /v1/deals/{deal}/lookup`), `POST /v1/plan`, schemes, settings and the IEC check are never refused for budget. `POST /v1/intake` can also answer 402 part-way (the sentence was read but the products could not be looked up); the website treats it the same.

Other statuses, and what the website shows for them:

| Status | Body | Meaning | The website |
|---|---|---|---|
| 402 | JSON, `budget_exhausted` | the allowance is used up | the message above |
| 403 | JSON, `error.code` = `cross_site` | the Worker refuses a POST that a page on another website made the browser send. The site's own pages never see it | as "cannot right now" |
| 429 | text `too many requests` | too fast; try again in a minute | as "cannot right now" |
| 502 | text `language service unavailable` | Sarvam failed | as "cannot right now" |
| 502 | JSON, `error.code` = `api_offline` | the Worker could not reach the API (laptop off) | "We cannot read sentences right now…"; product search falls back to the published list; the plan page says it cannot load and offers "Try again" |
| 503 | text | no Sarvam key, or the database is down | as "cannot right now" |

`GET /v1/settings` also carries `budget_visitor_credits` and `analytics_visitor_data`.

`GET /v1/privacy/me` returns what is held about this browser. The privacy page links to it ("Open the record for this browser"):
```
{"visitor":"Ab3…22 chars","retention_days":90,"budget":{"credits":5,"used":1.3425},
 "stored":{"first_seen":"…","last_seen":"…","addr":"203.0.113.7","device_class":"phone","os":"Android","browser":"Chrome",
           "user_agent":"…","accept_language":"…","country":"IN","region":"…","city":"…","asn":55836,"network":"…",
           "screen_w":412,"screen_h":915,"viewport_w":412,"viewport_h":780,"device_memory":4,"conn":"4g","timezone":"Asia/Kolkata","no_track":false}}
```
`visitor` and `stored` are `null` for a browser with no cookie yet. It never sets a cookie.

### What the tracker sends

`web/lib/track.ts` posts batches to `/e`:

```
{"sid":"…","lang":"hi","app":"0.1.0","device":"mobile","conn":"4g",
 "client":{"screen_w":412,"screen_h":915,"viewport_w":412,"viewport_h":780,"memory_gb":4,"tz":"Asia/Kolkata"},
 "events":[…]}
```

| Field | From | Accepted |
|---|---|---|
| `client.screen_w`, `screen_h` | `screen.width`, `screen.height` | 1 to 20000 |
| `client.viewport_w`, `viewport_h` | `innerWidth`, `innerHeight` | 1 to 20000 |
| `client.memory_gb` | `navigator.deviceMemory` (left out where the browser has none) | 0.25 to 64 |
| `client.tz` | `Intl.DateTimeFormat().resolvedOptions().timeZone` | an IANA name such as `Asia/Kolkata` |
| `conn` | `navigator.connection.effectiveType` | `slow-2g`, `2g`, `3g`, `4g` or empty |
| `lang` | the language of the page | a site language |
| `consent` | not sent: the site does not ask | `true`, `false`, or left out |

Nothing else about the device is sent: no canvas, fonts, plugins, battery or audio fingerprint (`clientFields` in `track.ts`, with a test). The API drops anything not listed. Each event's `screen` is the page's path without the base path (`/en/plan/`), the same locally and on the public site.

The API adds the rest itself: the visitor cookie, the address, the User-Agent and what it says (phone/tablet/desktop, OS, browser), `Accept-Language`, and the country, region, city and network that Cloudflare reports.

What `consent` does, for when the site asks: `false` stores the events with nothing that identifies the visitor and sets no cookie. Left out, the administrator's setting decides (`analytics_visitor_data`: today `1`, store unless refused; `2`, store only with `consent: true`). A browser that sends Do Not Track or Global Privacy Control sends nothing from the tracker at all, and `/e` would not record it if it did.

### The notice on first visit, and the privacy page

One line under the header, in the static page, with a link to the privacy page and an "OK" (`web/components/Notice.tsx`):

> This site sets one cookie and notes your device type and network address, to keep voice and sentence search from being overused and to see how the site is used. Details

It is information, not a question: nothing waits for it, and the site works the same with it open. Closing it, opening the privacy page or leaving the site marks it as shown (`ineuro:notice` in `localStorage`), and a device that has seen it never paints it again, so nothing on the page moves.

The privacy page is `/{lang}/privacy/`, linked from every page's footer. Its words are in `web/dictionaries/en.ts` under `privacy`, taken from [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md), Part 1, in English for every language until translations resume. **It needs the owner's and a lawyer's check**: the open questions are in Part 3 of the draft, and it states two figures as fact, 90 days of retention (the `visitor_retention_days` setting) and deletion within 7 days of a request.

## Check after the first deploy

These could not be confirmed on an official page, or depend on how the existing site is served:

1. **The route in front of the existing site.** `www.dhruvagarwal.in` is a Cloudflare Pages project. A Worker route on a path under a Pages custom domain is a common pattern but is not documented. `deploy/demo.sh --check` is the test: the existing site still answers with its old title, and the new path answers.
2. **`assets.base_path`** is new: Cloudflare's changelog of 11 Nov 2026 ("Serve a Worker's static assets from a URL path") gives Wrangler 4.148.0 as the first version and says paths in `_headers` and `run_worker_first` are written with the full public path, as they are here. It does not say how the 404 page or the address without its final slash behave under a prefix: the first lines of "The site under…" in `deploy/demo.sh --check` are the test. The same shape was tried on this computer with `wrangler dev` and behaved: 308 to the slash, the site's own 404 page with status 404.
3. **The tunnel's `path:` rule** in `config.yml` is a regular expression, as Cloudflare's configuration-file page describes; whether it must match the whole path is not stated, so it is written with `^` and `$`. `deploy/demo.sh` runs `cloudflared tunnel ingress validate` on the file before it starts, and `cloudflared tunnel --config deploy/tunnel/config.yml ingress rule https://ineuro-api.dhruvagarwal.in/admin/settings` must name the `http_status:404` rule. If `cloudflared` rejects the file, delete that line: the Worker and the API still keep `/admin` private.
4. **Admin stays private** relies on Cloudflare adding `CF-Connecting-IP` / `X-Forwarded-For` to every request it forwards. The tunnel lines of `deploy/demo.sh --check` prove it.
5. **Tunnel on the free plan** is reported free (Zero Trust Free); the sign-up screen will say.
6. **Sarvam prices** are estimates read on 29 Dec 2026. Compare `/admin/budget` with Sarvam's dashboard after a day and correct the `price_*` settings if they differ. Whether the chat model's reasoning tokens are billed as output is not stated; the API charges the token counts Sarvam returns.
7. **Voice length is estimated high.** Compressed audio is counted at 24 kbit/s, so a clip may be charged up to a few times its real length (never more than 30 seconds, ₹0.245). A recording made below 24 kbit/s on purpose is counted short, by up to four times; the per-address and site caps still apply.
8. **A request the visitor abandons is charged** as if it had succeeded (the estimate, since no answer came back). Sarvam may or may not bill a call that is cut off; compare with its dashboard as in 6.
9. **The worst day.** Someone who changes address and clears the cookie is stopped only by the site-wide cap: at the default that is ₹200 a day until you notice, and the paid features are off for everyone else for the rest of that day. For a demo consider a lower `budget_site_daily_credits`.

10. **The address without `www`.** The Worker's two routes are on `www.dhruvagarwal.in` only. `https://dhruvagarwal.in/sarvam/ineuro/` is answered by the existing site (its own "not found" page, or its forward to `www` if it has one). If people will type it without `www`, add a redirect rule in the Cloudflare dashboard from `dhruvagarwal.in/sarvam/ineuro*` to the `www` address; do not add routes for it, because a browser keeps the saved plan and the visitor cookie per address.

11. **Cloudflare's bot protection on the zone.** See [Check](#check): it stopped `curl` from this laptop on 29 Dec 2026. Whether it also stops the Worker's call to the tunnel's hostname can only be seen after deploying.

## What is not done yet

- **A lawyer's check of the notice and the privacy page**, and the owner's: [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md), Part 3. The page is in the build; whether analytics needs a yes first is an open question there.
- **Translations.** Nine of the eleven languages are still in progress. The budget message, the notice and the privacy page are English in every language.
- **A page for "not found".** An address with no page gets Next.js's plain English 404 page (status 404), with no link back.
- **Voice clips are counted long** until the recorder's bit rate is set (above).
- **Read-aloud model.** `bulbul:v3` at ₹3 per 1,000 characters is used because the code names no model. `bulbul:v4-flash` is ₹2; switching is a one-line change in `server/internal/sarvam/sarvam.go` plus `price_tts_kchar`, not made here because it changes the voice. The website does not use read-aloud today.
- **Hosting the data worker** (`make watch`) anywhere but the laptop.
