# Trade deals guide for Indian SMBs

Plan: [docs/PLAN.md](docs/PLAN.md) · Sources: [docs/RESOURCES.md](docs/RESOURCES.md)

## Run locally

Needs Docker (running), Go, Bun and make.

```
./run.sh
```

That starts the database, loads the data, and opens the API on http://localhost:8080 and the website on http://localhost:3000. It asks no questions, and a second run skips what is already done. Stop with Ctrl-C.

- **Search by sentence and voice** need a Sarvam key: put `SARVAM_API_KEY=...` in `.env` and run again. Without it the site, the product lookup, the plan and the guides still work.
- **First run** loads a saved copy of the data (`infra/snapshot/catalog.sql.gz`), so nothing is downloaded from the official sites.
- `./run.sh --lan` also opens the site to phones on the same Wi-Fi.
- `./run.sh --refresh` downloads the official data again (needs `pdftotext`, package poppler-utils).
- `./run.sh --spend` sends the product descriptions to Sarvam so search can match by meaning. This uses paid credits.
- `./run.sh --help` lists the rest. Single steps are in the `Makefile` (`make test`, `make snapshot`, ...).

All values in `infra/dev.env` are throwaway local ones.

## Layout

```
web/        static Next.js site
server/     Go: cmd/api (public), cmd/ingest (scheduled job), cmd/migrate
data/seed/  curated schemes (with step-by-step guides), watched sources and reference lists
infra/      docker-compose, Dockerfile, local env
docs/       plan and resources
chat.py     first Sarvam test call (reads SARVAM_API_KEY from .env)
```

## Admin (reviewer) endpoints

Send `Authorization: Bearer $ADMIN_TOKEN`.

- `GET /admin/review` – new official notices awaiting review, with the schemes they may affect
- `POST /admin/review/{id}/resolve` – body `{"status":"approved"}` or `{"status":"dismissed"}`
- `GET /admin/analytics/summary` – events and sessions per day
