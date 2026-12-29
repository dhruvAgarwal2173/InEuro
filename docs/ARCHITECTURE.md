# Technical overview

## The parts

```mermaid
flowchart LR
  subgraph Browser
    W[Static Next.js site<br/>one flow state machine<br/>profile in localStorage]
  end
  subgraph Server
    A[Go API<br/>cmd/api]
    I[Go data worker<br/>cmd/ingest]
  end
  DB[(PostgreSQL 16<br/>+ pgvector)]
  S[Sarvam<br/>speech, chat, translate, embeddings]
  G[Official sources<br/>DGFT, EU schedule, Eurostat]
  W -- "/v1/intake, /v1/plan, /v1/deals/../lookup, /v1/iec" --> A
  A --> DB
  A -- "only for a sentence or voice" --> S
  I --> DB
  I -- "reads public pages and files" --> G
  I -- "writes catalogue JSON" --> W
```

| Part | Where | What it does |
|---|---|---|
| Website | `web/` | Next.js 16 static export, React 19, Tailwind 4, Bun. Pages are plain files; scheme, deal and guide text is read from JSON under `web/public/catalog/<lang>/`. |
| API | `server/cmd/api` | Go (chi, pgx). Answers the few things that need the database or Sarvam. Holds no user accounts. |
| Data worker | `server/cmd/ingest` | Loads curated seed data, downloads and reads official files, builds the product table, writes the catalogue JSON. Runs on a schedule (`make watch`). |
| Database | Docker | PostgreSQL 16 with pgvector. Schemas: `catalog` (published data), `app` (settings), `analytics` (page events). |
| Migrations | `server/db/migrations` | goose, applied by `server/cmd/migrate`. |

## What happens when someone uses it

1. **Product.** The person types a word or two and picks from a list (`GET /v1/deals/eu/lookup`), or sends or speaks a sentence (`POST /v1/intake`).
2. **Two questions.** Which state, and whether they already export. Facts the sentence already gave are not asked again.
3. **Plan.** `POST /v1/plan` returns facts only: how much the EU buys, India's share, what the deal does to the duty, three next steps, matching schemes and who can help. The page writes the sentences from templates.
4. **Saved on the device.** The plan and its ticked steps live in `localStorage`. No name, PAN or IEC number is stored.

The whole of steps 1 to 4 runs on one typed state machine, `web/lib/flow.ts`. Its states and transitions are documented in [FLOW.md](FLOW.md), and a test fails if the document and the code differ.

## Product search

A product is found in this order, stopping at the first that answers:

1. **Product code** (4 to 8 digits).
2. **Trade name** from a curated alias list (`data/seed/aliases.yaml`), for example "achar" or "coco peat".
3. **Words** in India's tariff wording and the EU schedule, ranked so a product named by the word beats one that only mentions it.
4. **Meaning**: nearest product vectors (pgvector). Used only when the first three find nothing.

For a sentence, the chat model reads out the products, the state and export status in one call, and code links each product to tariff lines and schemes. Schemes are matched by rules in `data/seed/matching.yaml`, not by the model.

## Where paid calls happen

| Action | Sarvam calls |
|---|---|
| Typing and picking a product, tapping answers, opening a plan | none |
| Sending a sentence | one chat call |
| Speaking | one speech-to-text call per recording, plus one chat call for the first answer |
| Spoken follow-up ("Tamil Nadu", "not yet") | one speech-to-text call; matched in code |
| `./run.sh --spend`, `make translate*` | bulk embedding or translation, on request only |

## Data and where it comes from

| Data | Source | Loaded by |
|---|---|---|
| Schemes, guides, plan steps, deals | Curated in `data/seed/*.yaml` from official pages | `make seed` |
| India's tariff lines | DGFT | `make tariff` |
| RoDTEP rates (Appendix 4R) | DGFT PDF | `make lookups` |
| EU deal tariff schedule | European Commission, Appendix 2-A-1 | `make deal-tariff` |
| EU import figures | Eurostat Comext, dataset DS-045409 | `make deal-tariff` |

Table-by-table detail is in [SCHEMA.md](SCHEMA.md). Source links are in [RESOURCES.md](RESOURCES.md).

## API

| Route | Purpose |
|---|---|
| `POST /v1/intake` | read a sentence: products, state, export status |
| `POST /v1/intake/voice` | speech to text |
| `GET /v1/deals/{deal}/lookup?q=` | find products in a deal's tariff schedule |
| `POST /v1/plan` | facts for a plan; no model call |
| `POST /v1/iec/start`, `/again`, `/check` | look up an IEC through DGFT's public form |
| `GET /v1/schemes`, `/v1/schemes/{slug}` | scheme data |
| `GET /v1/settings` | settings the page needs, such as voice timings |
| `/admin/*` | reviewer and settings endpoints, behind `ADMIN_TOKEN` |

## Privacy

- No accounts. The profile stays in the browser.
- Typed and spoken text is sent to the API to be answered and is not stored.
- Analytics records page paths and button names, never what was typed.
- The IEC check passes the person's entry to DGFT's public form and keeps nothing.

## Further reading

- [FLOW.md](FLOW.md): the flow state machine and the plan contract
- [SCHEMA.md](SCHEMA.md): database tables and how search reads them
- [PLAN.md](PLAN.md): the original product plan
- [TASKS.md](TASKS.md): open work
- [search-lesson.html](search-lesson.html): an animated walk through the search
