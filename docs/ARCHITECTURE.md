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
| Database | Docker | PostgreSQL 16 with pgvector. Schemas: `catalog` (published data), `app` (settings), `analytics` (page events), `usage` (visitors and what the paid features cost). |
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

Every paid call a visitor causes goes through a spending budget (`server/internal/budget`): 5 credits per visitor, 50 per network address a day, 200 for the whole site a day (1 credit = ₹1; all three are settings). The cost of each call is estimated from a price table, checked before the call and written to a ledger after it. At a cap the paid routes answer HTTP 402 and the typed product lookup keeps working. Details: [SCHEMA.md](SCHEMA.md), "Visitors and spending".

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
| `POST /v1/intake/translate`, `/v1/intake/speak` | an answer in the visitor's language; an answer read aloud |
| `GET /v1/deals/{deal}/lookup?q=` | find products in a deal's tariff schedule |
| `POST /v1/plan` | facts for a plan; no model call |
| `POST /v1/iec/start`, `/again`, `/check` | look up an IEC through DGFT's public form |
| `POST /v1/lookup/{kind}/start`, `/again`, `/check` | look up a drug licence (`drug-licence`, the national drugs licensing portal) or a Udyam number (`udyam`) through the official public form |
| `GET /v1/schemes`, `/v1/schemes/{slug}` | scheme data |
| `GET /v1/settings` | settings the page needs, such as voice timings and the visitor's allowance |
| `GET /v1/privacy/me` | what is held about the browser that asks, and how much of its allowance it has used |
| `POST /e` | usage events from the page |
| `GET /healthz`, `/livez` | health: with and without a database check |
| `/admin/*` | reviewer, settings, budget totals and visitor-data endpoints, behind `ADMIN_TOKEN`; never reachable through the public address |

The four `/v1/intake*` routes spend credits and answer HTTP 402 when a spending cap is reached.

## Official lookups run from our page

Three official lookups are protected by a picture code and have no open API: DGFT's "View any IEC" (`server/internal/iec`), the drug licence check on the national drugs licensing portal and the Udyam number check on the MSME registration site (both `server/internal/lookup`). Each works the same way:

1. `start`: the API opens the official page, keeps that site's session cookie and form token in memory, fetches the picture code and returns `{id, picture}` (the picture as a data address).
2. The visitor reads the picture and types it with their number. **The picture is never read by a program.** `again` fetches a new picture.
3. `check`: the API submits the official form once, as the page's own button would, and reads the answer into `{result, name, number, type, status, valid, issued}`. `result` is `found`, `not_found`, `wrong_code` (with a new `picture`), `expired`, `unreadable` or `unavailable`.

A visit lives 5 minutes; at most 500 are open at once; a request body is at most 2 KB; the routes allow 12 calls a minute per address. The number is passed through and forgotten: not stored, not logged. The website keeps nothing either (`web/components/RelayCheck.tsx` holds the answer in memory only).

Only a short list of labels is read from an answer page (name, number, type, status, validity, issue date). Any other answer is `unreadable`, and the page then offers the official lookup in a new tab; the same link is offered when the site cannot be reached. A row of the licences catalogue turns its lookup on with `relay: <kind>` (allowed names: `licenceRelays` in `server/internal/ingest/licences.go`); its `check` link stays as the fallback.

REVIEW: the answer pages of the drug licence and Udyam lookups have not been seen, because reading one means submitting the form. Their readers are tested against stand-ins only. Check each with one real number before relying on it. `LOOKUP_LIVE=1 go test ./internal/lookup -run Live` fetches the two official pages and a picture from each, and submits nothing.

## Privacy

- No accounts. The profile (products, state, plan) stays in the browser, in `localStorage` under `ineuro:profile`. Every key the site keeps there starts with `ineuro:`, because the public site shares its address with another site.
- Typed and spoken text is sent to the API to be answered and is **not stored**. It goes to Sarvam to be processed.
- **A visitor is recorded.** The API sets one signed cookie (`ineuro_vid`, HttpOnly) and stores, per browser: the cookie id, the network address, the User-Agent and what it says (phone/tablet/desktop, OS, browser), `Accept-Language`, the country, region, city and network Cloudflare reports, and the screen size, memory, connection type and time zone the page sends. This is personal data under India's DPDP Act and the EU's GDPR.
- **Why:** to cap what each visitor, each address and the whole site can spend on paid calls, and to see how the site is used. Each analytics event and each ledger row carries the cookie id, the address and the device type. The ledger holds the route and the estimated cost, never text or audio.
- **Analytics** records page paths and button names, never what was typed. A browser that sends Do Not Track or Global Privacy Control is not recorded by analytics at all; on a paid route only its cookie id and address are kept, because the budget needs them.
- **Kept for 90 days** (`visitor_retention_days`). The API then deletes the visitor's record and blanks the cookie id and address on events and ledger rows, leaving counts.
- **Nothing personal is logged**, shared or put in the catalogue snapshot. An administrator can export or delete one visitor's data by cookie id or address.
- The IEC check passes the person's entry to DGFT's public form and keeps nothing.
- The drug licence and Udyam checks do the same with their official sites (see "Official lookups run from our page").
- **Visitors are told.** A one-line notice under the header on a first visit says that the site sets one cookie and notes the device type and network address, and links to the privacy page, `/{lang}/privacy/`, which is also linked from every footer. The page says what is kept, why, who else handles it, for how long, and how to see or delete it (a link to `GET /v1/privacy/me`, and a contact address given when the site is built). The notice asks nothing; whether analytics needs a yes first is one of the lawyer's points.
- The website's tracker sends six device fields and no more (`clientFields` in `web/lib/track.ts`): screen and window size, device memory, time zone.

The rules are enforced in `server/internal/visitor`. Tables: [SCHEMA.md](SCHEMA.md), "Visitors and spending". The wording visitors see is in `web/dictionaries/en.ts` (`notice`, `privacy`); where it comes from, and the points a lawyer must confirm (consent for analytics in particular): [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md).

## Deployment

One Cloudflare Worker on `www.dhruvagarwal.in/sarvam/ineuro` serves the static site and passes `/sarvam/ineuro/api/*` to the API, so the browser sees a single address. For the demo the API and database run on a laptop behind a Cloudflare Tunnel; moving to Fly.io and Neon changes one Worker setting. Behind the Worker the API reads the visitor's address from the Worker's headers (`TRUST_PROXY`) and refuses requests without the Worker's secret (`PROXY_SECRET`); with `TRUST_PROXY` set it does not start unless that secret, the cookie key (`VISITOR_SECRET`) and a long `ADMIN_TOKEN` are all there. The Worker refuses a POST made from another website and passes on only the visitor cookie. The website is built for that path with one setting, `NEXT_PUBLIC_BASE_PATH` (`web/lib/paths.ts`); unset, it sits at `/` as in local development. Steps: [DEPLOY.md](DEPLOY.md). Files: `deploy/` (`demo.sh` runs the demo, `build-site.sh` builds the site).

## Further reading

- [FLOW.md](FLOW.md): the flow state machine and the plan contract
- [DEPLOY.md](DEPLOY.md): putting it on the internet, the spending budget, visitor data
- [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md): draft privacy notice and the points for a lawyer
- [SCHEMA.md](SCHEMA.md): database tables and how search reads them
- [PLAN.md](PLAN.md): the original product plan
- [TASKS.md](TASKS.md): open work
- [search-lesson.html](search-lesson.html): an animated walk through the search
