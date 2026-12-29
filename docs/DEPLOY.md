# Deploy

The site goes live at **https://www.dhruvagarwal.in/sarvam/ineuro/**, a path on the existing site. Nothing else on `www.dhruvagarwal.in` changes.

```
browser ── https://www.dhruvagarwal.in/sarvam/ineuro/…
              │
        Cloudflare Worker "ineuro"                      deploy/worker
              ├─ pages and files  → static assets (deploy/worker/site), no Worker code runs
              └─ /sarvam/ineuro/api/*  → API_ORIGIN, prefix removed, only /healthz /e /v1/*
                        │
        demo:  Cloudflare Tunnel → this laptop :8090 (deploy/serve-api.sh) → PostgreSQL in Docker
        later: https://ineuro-api.fly.dev (Fly.io, Singapore)              → Neon (Singapore)
```

The browser sees one address, so there is no CORS and the microphone works (https). Moving the API from the laptop to Fly.io is one line: `API_ORIGIN` in `deploy/worker/wrangler.jsonc`.

**Not ready yet:** the website cannot be built under a path today. `deploy/build-site.sh` checks this and stops with a message. See [What is not done yet](#what-is-not-done-yet). Everything else below is ready.

## Demo: laptop + tunnel

You need: the Cloudflare account that holds `dhruvagarwal.in`, and on the laptop Docker, Go, Bun, Node 20+ and make (the same as [SETUP.md](SETUP.md)).

1. **Data and database** (once; skip if `./run.sh` has ever run here):
   ```
   ./run.sh --setup
   ```

2. **Install cloudflared** (Debian/Ubuntu; other systems: Cloudflare's "Downloads" page):
   ```
   curl -L -o /tmp/cloudflared.deb https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64.deb
   sudo dpkg -i /tmp/cloudflared.deb
   ```

3. **Create the tunnel** (once). The first command opens a browser: choose `dhruvagarwal.in`.
   ```
   cloudflared tunnel login
   cloudflared tunnel create ineuro-api
   cloudflared tunnel route dns ineuro-api ineuro-api.dhruvagarwal.in
   cp deploy/tunnel/config.yml.example deploy/tunnel/config.yml
   ```
   Open `deploy/tunnel/config.yml` and fill in the tunnel's UUID and the credentials file path that `create` printed. Then check the file (this reads it and contacts nothing):
   ```
   cloudflared tunnel --config deploy/tunnel/config.yml ingress validate
   cloudflared tunnel --config deploy/tunnel/config.yml ingress rule https://ineuro-api.dhruvagarwal.in/admin/settings   # must match the http_status:404 rule
   ```

4. **Start the public API** (leave it running):
   ```
   deploy/serve-api.sh
   ```
   The first run writes `deploy/.env` with three random secrets (never committed). It listens on port 8090 and does not disturb `./run.sh` on 8080.

   An API with `TRUST_PROXY` set refuses to start unless `PROXY_SECRET`, `VISITOR_SECRET` and `ADMIN_TOKEN` are all set, at least 24 characters, not a repeated pattern, and the first two different. The script takes care of this; on Fly.io the secrets do (below).

5. **Start the tunnel** (leave it running, in a second terminal):
   ```
   cloudflared tunnel --config deploy/tunnel/config.yml run
   ```
   Check it. The tunnel address must refuse everything except the health check, because only the Worker knows the secret:
   ```
   curl -s  https://ineuro-api.dhruvagarwal.in/healthz                                  # ok
   curl -si https://ineuro-api.dhruvagarwal.in/v1/settings | head -1                    # 403
   curl -si https://ineuro-api.dhruvagarwal.in/admin/settings | head -1                 # 404
   ```

6. **Build the website.** Stop `./run.sh` / `make web` first (the script refuses otherwise and says why), then:
   ```
   deploy/build-site.sh
   ```
   It builds with `NEXT_PUBLIC_BASE_PATH=/sarvam/ineuro` and `NEXT_PUBLIC_API_URL=/sarvam/ineuro/api`, checks the result, copies it to `deploy/worker/site` with a `_headers` file, and runs the Worker's tests. It deploys nothing.

7. **Deploy the Worker.** `login` opens a browser. The secret is piped from `deploy/.env` and never shown.
   ```
   cd deploy/worker
   bunx wrangler@latest login
   bunx wrangler@latest deploy
   ../serve-api.sh --print-proxy-secret | bunx wrangler@latest secret put PROXY_SECRET
   cd ../..
   ```
   Wrangler must be 4.148.0 or newer (`bunx wrangler@latest --version`).

8. **Verify.**
   ```
   B=https://www.dhruvagarwal.in/sarvam/ineuro
   curl -si $B | grep -iE '^HTTP|^location'                     # 308, location: /sarvam/ineuro/
   curl -si $B/en/ | grep -iE '^HTTP|permissions-policy'        # 200, microphone=(self)
   curl -si $B/no-such-page/ | head -1                          # 404, the site's own 404 page
   curl -s  $B/api/healthz                                      # ok
   curl -s  $B/api/v1/settings                                  # {"budget_visitor_credits":5,…}
   curl -si $B/api/admin/settings | head -1                     # 404: admin is never public
   curl -si https://www.dhruvagarwal.in/ | head -1              # the existing site, as before
   ```
   Then on a phone: open `$B/`, pick a product, open a plan, try the microphone.

### What must stay running

| What | How | If it stops |
|---|---|---|
| The laptop, awake and online | `systemd-inhibit --what=sleep:idle:handle-lid-switch deploy/serve-api.sh` keeps it awake while the API runs | pages still load; search, voice and plans show "not running right now" |
| PostgreSQL | Docker; `serve-api.sh` starts it | same |
| The public API | `deploy/serve-api.sh` | same |
| The tunnel | `cloudflared tunnel --config deploy/tunnel/config.yml run` | same |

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
Then Ctrl-C the tunnel and `serve-api.sh`. To remove the tunnel for good: `cloudflared tunnel delete ineuro-api`, and delete the `ineuro-api` DNS record in the Cloudflare dashboard.

### Rollback

- **A bad Worker or site deploy:** `cd deploy/worker && bunx wrangler@latest rollback` returns to the previous version (site files included).
- **A bad API build:** `git checkout <good commit>`, then restart `deploy/serve-api.sh`.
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

6. **Point the Worker at it:** in `deploy/worker/wrangler.jsonc` set `"API_ORIGIN": "https://ineuro-api.fly.dev"`, then `cd deploy/worker && bunx wrangler@latest deploy`. Verify as in step 8 above, then stop the tunnel.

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

## For the website team

### What the Worker expects from the website build

| | |
|---|---|
| Output | `web/out`, a static export with `trailingSlash: true` (as today) |
| `NEXT_PUBLIC_BASE_PATH=/sarvam/ineuro` | `next.config.ts` must use it as `basePath`. Every page, script, font and link then sits under it |
| `NEXT_PUBLIC_API_URL=/sarvam/ineuro/api` | already read by `web/lib/api.ts` |
| Needs the prefix by hand | the language redirect in `app/(root)/page.tsx` (`location.replace("/"+l+"/")` and the `<meta refresh>`), every `fetch("/catalog/…")`, and any plain `<a href="/…">` not made with `next/link` |
| Unset (local development) | both empty: everything works as today |

`deploy/build-site.sh --check` tells you whether an existing `web/out` passes.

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
          "message":"This browser has used up its free allowance for voice, sentence search, translation and read-aloud. Typing a product name still works.",
          "retry_at":null}}
```

| Field | Values |
|---|---|
| `error.code` | always `budget_exhausted` |
| `error.scope` | `visitor` (this browser's own allowance), `address` (their network's allowance for today), `site` (the whole site's allowance for today) |
| `error.message` | plain English, safe to show as it is; translate from `scope` for other languages |
| `error.retry_at` | RFC 3339 time the allowance starts again (the next midnight in India) for `address` and `site`; `null` for `visitor` |

A voice clip is charged by its size, because compressed audio does not say how long it is: it is counted at 24 kbit/s, up to 30 seconds (₹0.245). A browser's recorder left at its default (often 64 to 128 kbit/s) therefore has almost every clip counted as the full 30 seconds. Creating the recorder with `audioBitsPerSecond: 24000` (try it for transcription quality first) makes the count close to the real length and the upload a quarter of the size on a slow connection.

Show a plain message and keep the typed product picker working: the lookup (`GET /v1/deals/{deal}/lookup`), `POST /v1/plan`, schemes, settings and the IEC check are never refused for budget. `POST /v1/intake` can also answer 402 part-way (the sentence was read but the products could not be looked up); treat it the same.

Other statuses, so they are not confused with it:

| Status | Body | Meaning |
|---|---|---|
| 402 | JSON, `budget_exhausted` | the allowance is used up |
| 403 | JSON, `error.code` = `cross_site` | the Worker refuses a POST that a page on another website made the browser send. The site's own pages never see it |
| 429 | text `too many requests` | too fast; try again in a minute |
| 502 | text `language service unavailable` | Sarvam failed |
| 502 | JSON, `error.code` = `api_offline` | the Worker could not reach the API (laptop off) |
| 503 | text | no Sarvam key, or the database is down |

`GET /v1/settings` now also carries `budget_visitor_credits` (to say "5 free uses" without hard-coding it) and `analytics_visitor_data`.

`GET /v1/privacy/me` returns what is held about this browser, for a "your data" link:
```
{"visitor":"Ab3…22 chars","retention_days":90,"budget":{"credits":5,"used":1.3425},
 "stored":{"first_seen":"…","last_seen":"…","addr":"203.0.113.7","device_class":"phone","os":"Android","browser":"Chrome",
           "user_agent":"…","accept_language":"…","country":"IN","region":"…","city":"…","asn":55836,"network":"…",
           "screen_w":412,"screen_h":915,"viewport_w":412,"viewport_h":780,"device_memory":4,"conn":"4g","timezone":"Asia/Kolkata","no_track":false}}
```
`visitor` and `stored` are `null` for a browser with no cookie yet. It never sets a cookie.

### What the tracker should send

`web/lib/track.ts` posts batches to `/e`. Two optional fields are new; a batch without them is accepted as before.

```
{"sid":"…","lang":"hi","app":"0.1.0","device":"mobile","conn":"4g",
 "client":{"screen_w":412,"screen_h":915,"viewport_w":412,"viewport_h":780,"memory_gb":4,"tz":"Asia/Kolkata"},
 "consent":true,
 "events":[…]}
```

| Field | From | Accepted |
|---|---|---|
| `client.screen_w`, `screen_h` | `screen.width`, `screen.height` | 1 to 20000 |
| `client.viewport_w`, `viewport_h` | `innerWidth`, `innerHeight` | 1 to 20000 |
| `client.memory_gb` | `navigator.deviceMemory` (leave out where undefined) | 0.25 to 64 |
| `client.tz` | `Intl.DateTimeFormat().resolvedOptions().timeZone` | an IANA name such as `Asia/Kolkata` |
| `conn` (already sent) | `navigator.connection.effectiveType` | `slow-2g`, `2g`, `3g`, `4g` or empty |
| `consent` | the visitor's choice, once the site asks | `true`, `false`, or leave out |

Send nothing else about the device: no canvas, fonts, plugins, battery or audio fingerprint. The API drops anything not listed.

The API adds the rest itself: the visitor cookie, the address, the User-Agent and what it says (phone/tablet/desktop, OS, browser), `Accept-Language`, and the country, region, city and network that Cloudflare reports.

What `consent` does: `false` stores the events with nothing that identifies the visitor and sets no cookie. Left out, the administrator's setting decides (`analytics_visitor_data`: today `1`, store unless refused; `2`, store only with `consent: true`). A browser that sends Do Not Track or Global Privacy Control is never recorded by `/e`; the tracker already sends nothing for those.

The comment at the top of `track.ts` ("No cookies, no storage, no identifiers") is no longer true of the whole system: the API sets one cookie, `ineuro_vid` (HttpOnly, so scripts cannot read it).

### The notice on first visit

One line, shown once, with a link to the privacy page:

> This site sets one cookie and notes your device type and network address, to stop the free voice and search features being overused and to see how the site is used. [Details](privacy)

Wording for the privacy page itself is drafted in [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md). Both need the owner's and a lawyer's check before they go up.

## Check after the first deploy

These could not be confirmed on an official page, or depend on how the existing site is served:

1. **The route in front of the existing site.** What serves `www.dhruvagarwal.in` could not be seen from outside. If it is a Cloudflare Pages custom domain, a Worker route on a path under it is a common pattern but is not documented. Step 8's last line (the existing site still answers) and its first lines (the new path answers) are the test.
2. **`assets.base_path`** is new: Cloudflare's changelog of 11 Nov 2026 ("Serve a Worker's static assets from a URL path") gives Wrangler 4.148.0 as the first version and says paths in `_headers` and `run_worker_first` are written with the full public path, as they are here. It does not say how the 404 page or the address without its final slash behave under a prefix: step 8's first three lines are the test.
3. **The tunnel's `path:` rule** in `config.yml` is a regular expression, as Cloudflare's configuration-file page describes; whether it must match the whole path is not stated, so it is written with `^` and `$`. Step 3's two `ingress` commands check it. If `cloudflared` rejects the file, delete that line: the Worker and the API still keep `/admin` private (step 5's third check must still say 404).
4. **Admin stays private** relies on Cloudflare adding `CF-Connecting-IP` / `X-Forwarded-For` to every request it forwards. Step 5's third check proves it.
5. **Tunnel on the free plan** is reported free (Zero Trust Free); the sign-up screen will say.
6. **Sarvam prices** are estimates read on 29 Dec 2026. Compare `/admin/budget` with Sarvam's dashboard after a day and correct the `price_*` settings if they differ. Whether the chat model's reasoning tokens are billed as output is not stated; the API charges the token counts Sarvam returns.
7. **Voice length is estimated high.** Compressed audio is counted at 24 kbit/s, so a clip may be charged up to a few times its real length (never more than 30 seconds, ₹0.245). A recording made below 24 kbit/s on purpose is counted short, by up to four times; the per-address and site caps still apply.
8. **A request the visitor abandons is charged** as if it had succeeded (the estimate, since no answer came back). Sarvam may or may not bill a call that is cut off; compare with its dashboard as in 6.
9. **The worst day.** Someone who changes address and clears the cookie is stopped only by the site-wide cap: at the default that is ₹200 a day until you notice, and the paid features are off for everyone else for the rest of that day. For a demo consider a lower `budget_site_daily_credits`.

## What is not done yet

- **The base path in the website.** Owned by another change (after the restyle). Until it lands, step 6 stops with a clear message and nothing can go live. The contract is in [For the website team](#for-the-website-team).
- **The website does not handle 402 yet**, send the `client` fields, or show the first-visit notice. All three are specified above.
- **A privacy page.** Draft wording only, in [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md); it needs a contact address and a lawyer's check.
- **Translations.** Nine of the eleven languages are still in progress; the 402 message is English only.
- **Read-aloud model.** `bulbul:v3` at ₹3 per 1,000 characters is used because the code names no model. `bulbul:v4-flash` is ₹2; switching is a one-line change in `server/internal/sarvam/sarvam.go` plus `price_tts_kchar`, not made here because it changes the voice.
- **Hosting the data worker** (`make watch`) anywhere but the laptop.
