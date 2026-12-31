# Local setup

## What you need

| Tool | Why |
|---|---|
| Docker, running | PostgreSQL 16 with pgvector, on port 54329 |
| Go 1.26+ | the API and the data worker |
| Bun | the website |
| make | runs the single steps |

Optional: `pdftotext` (package `poppler-utils`), only for `./run.sh --refresh` and for reading notices.

Optional, for reading scanned notices (`make read`, and every `make ingest` run): a local OCR program. Most DGFT notices are scans. `make ocr` installs Indra OCR into `.ocr/` (Python 3.10 or newer; about 500 MB with its models, fetched once from Hugging Face). After that, reading runs on this machine's CPU and nothing is sent anywhere: the reader keeps the program offline. If `tesseract` is installed it is used when Indra is not there or fails. With neither, a scanned notice is left unread and tried again on the next run. `PDFREAD_OCR=indra|tesseract` forces one. Indra's default models are under a modified OpenRAIL-M licence: free for research, personal use and companies under $5M in funding or revenue, and not for a service that competes with Datalab's API.

## Start

```
git clone git@github.com:dhruvAgarwal2173/InEuro.git
cd InEuro
./run.sh
```

- Website: http://localhost:3000
- API: http://localhost:8080
- Stop with Ctrl-C. The database keeps running; `make down` stops it.

The script asks no questions. A first run loads the saved data in `infra/snapshot/catalog.sql.gz`, so nothing is downloaded from official sites. A second run skips what is already done.

## The Sarvam key

Search by sentence, voice input and translated answers call Sarvam and need a key. Put it in `.env` at the project root:

```
SARVAM_API_KEY=your-key
```

`.env` is never committed. Without a key the site still works: product lookup by code, trade name and words, the export plan, schemes, deals and guides.

## Options

| Command | What it does |
|---|---|
| `./run.sh --lan` | Also opens the site to phones on the same Wi-Fi, over https so the microphone works. The phone warns about the certificate once: choose Advanced, then Proceed. |
| `./run.sh --refresh` | Downloads the official data again: India's tariff schedule, the RoDTEP list, the EU deal schedule and EU import figures. Needs `pdftotext`. |
| `./run.sh --spend` | Sends about 12,600 product descriptions to Sarvam to be embedded, which turns on search by meaning. **This uses paid credits.** |
| `./run.sh --setup` | Sets up only; does not start the API or the website. |

## Single steps

`run.sh` calls these; run them by hand when you change one part.

| Command | What it does |
|---|---|
| `make up` / `make down` | start or stop the database |
| `make migrate` | apply database migrations |
| `make seed` | load schemes, guides, deals and plan steps from `data/seed` |
| `make export` | write the catalogue JSON the website reads |
| `make api` / `make web` | start the API or the website alone |
| `make test` | Go tests |
| `make mocktest` | search, plan and lookup against the real tables with a stand-in for Sarvam; uses no credits |
| `make snapshot` | save the local data to `infra/snapshot/catalog.sql.gz` |
| `make settings` | show the settings an administrator can change (voice timings, spending caps, prices, retention) |
| `make budget` | today's spending on Sarvam against the caps |
| `cd web && bun test` | tests for the flow state machine, the site's paths and storage keys, and what the tracker sends |
| `cd web && bun run typecheck` | type check |

Translation (`make translate`, `make translate-catalog`) costs credits; each shows the character count and stops unless run with `CONFIRM=yes`.

## The public site

Not part of local setup: [DEPLOY.md](DEPLOY.md). In short, `deploy/demo.sh` serves the API from this computer through a Cloudflare Tunnel (port 8090, beside `./run.sh`'s 8080), and `CONTACT_EMAIL=you@your-domain deploy/build-site.sh` builds the website for its public path in a copy of `web/`, so `./run.sh` can stay running. Never run `bun run build` in `web/` while `./run.sh` is up: the two share `web/.next`.

## Trouble

- **"Port 3000 (or 8080) is already in use"**: an earlier run is still going. Stop it and run again.
- **"Docker is installed but not running"**: start Docker.
- **Search says it cannot reach the service**: the key is missing or the Sarvam account has no credits. The typed product list still works.
- **Paid features answer 402**: a spending cap is reached (5 credits per browser, 50 per address a day, 200 for the site a day). `make budget` shows the totals; `make setting KEY=budget_address_daily_credits VALUE=0` turns a cap off locally.
- **The plan saved in the browser is gone after an update**: the site now keeps it under `ineuro:profile` (it was `profile`). The old one is copied across the first time a page opens; if the browser's storage was cleared in between, answer the three questions again.
- **Logs**: `.run/api.log`, `.run/web.log`, `.run/watch.log`; for the public API and tunnel, `.run/demo-api.log` and `.run/demo-tunnel.log`.

All values in `infra/dev.env` are throwaway local ones. Do not reuse them on a hosted server.
