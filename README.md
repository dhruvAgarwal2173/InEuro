# Trade deals guide for Indian SMBs

Plan: [docs/PLAN.md](docs/PLAN.md) · Sources: [docs/RESOURCES.md](docs/RESOURCES.md)

## Run locally

Needs Docker, Go, Bun and `pdftotext` (poppler-utils). All values in `infra/dev.env` are throwaway local ones.

```
make up        # start Postgres (port 54329)
make migrate   # create the schema
make seed      # load the curated schemes and sources from data/seed
make ingest    # one refresh run: checks the official pages that are due
make lookups   # download and load reference lists (RoDTEP Appendix 4R); needs pdftotext (poppler-utils)
make export    # write the catalogue JSON the website is built from
make api       # API on http://localhost:8080
make web       # website on http://localhost:3000 (first: cd web && bun install)
make test
```

The 4-hourly refresh is `make ingest` on a schedule; locally, run it by hand or from cron.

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
