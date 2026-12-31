# Database schema guide

Written for a program (for example a future MCP server) that has to answer questions from this
database without reading the application code. It says what each table means, how tables join,
which values are allowed, and which queries answer the common questions.

Checked against the live local database on 28 Dec 2026 (migrations 0001 to 0013); the sections on
visitors, spending and settings on 29 Dec 2026 (migration 0017). The migrations in
`server/db/migrations/` are the source of truth; update this file when you add one.

## Basics

- PostgreSQL 16 with the `vector` extension (pgvector).
- Four schemas: `catalog` (the content), `app` (settings an administrator can change), `analytics` (usage events) and `usage` (visitors and what the paid features cost; migration 0017).
- **`analytics` and `usage` hold personal data** (a network address, a cookie id, a device description). `catalog` and `app` hold none.
- Roles: `role_ingest` reads and writes `catalog`. `role_api` reads `catalog` and writes `app.setting`, `analytics` and `usage`.
  **A read-only tool should connect as a login that has `role_api` rights on `catalog` and nothing on `analytics` or `usage`.**
- Codes are text, never numbers: HS codes keep their leading zeros (`08011100`).
- Language codes look like `hi-IN`. Scheme ids (`slug`) look like `rodtep`.
- Catalogue content is written in English. Translations of it are stored in `catalog.translation` and published per language by the export step.

## Map

```
source ──< source_snapshot
source ──< source_item ──< review_item              (what changed on official sites; awaits a person)

scheme ──< scheme_version                           (scheme.current_version picks the live one)
scheme ──< scheme_product >── product               (which scheme covers which product, and the rate)

lookup ──< rodtep_rate                              (Appendix 4R exactly as printed)
lookup ──< scheme_product                           (where a rate came from)
tariff_line                                         (India's full tariff schedule from DGFT; product is built from it)
hs_heading                                          (international names for 4 and 6 digit HS codes; fallback only)

guide, journey                                      (step-by-step guides and the two user paths)
action                                              (the steps a plan can show; POST /v1/plan returns their ids)
licence ──< licence_product >── tariff_line         (what a product needs before export, by tariff code prefix)
source_item ──< notice_product                      (which products a DGFT export-policy notice is about)
licence ──< notice_product                          (set when the link came from a policy row's watch words)
source_item ──o notice_note                        (what the notice decided, read by hand; joined by number and date)
licence, notice_note ──> export_position           (the facts about each tariff code, reconciled into one position)
analytics.event                                     (usage events; names the visitor and address for 90 days)
usage.visitor ──< usage.ledger                      (browsers seen, and what each paid request cost; PERSONAL DATA)
usage.visitor ──< analytics.event                   (by the visitor id; no foreign key, rows outlive the visitor)
app.setting                                         (values an administrator can change, including the spending caps)
```

## Schemes

### catalog.scheme (22 rows)
One row per government scheme.

| Column | Type | Meaning |
|---|---|---|
| slug | text, PK | Stable id used in URLs and joins, e.g. `rodtep`, `trace` |
| name | text | Display name |
| body | text | Ministry or agency that runs it |
| category | text | `tax-refund`, `duty-free-inputs`, `finance`, `market-access`, `certification`, `insurance`, `state`, `other` |
| status | text | `active`, `expiring`, `expired`, `announced` |
| valid_to | date, null | Last day the scheme applies, when one is published |
| watch_keywords | text[] | Words that tag a new official notice as being about this scheme |
| current_version | int | The live row in `scheme_version` |
| match | jsonb | The rules that decide when this scheme is suggested to a business. Loaded from `data/seed/matching.yaml`. See below |
| updated_at | timestamptz | |

#### scheme.match
The search never asks a language model which schemes fit. Code compares what the owner said with these keys (`intake.ChooseSchemes`).

| Key | Values | Meaning |
|---|---|---|
| sells | array of `goods`, `services` | Who the scheme is for. A services business is not shown a goods-only scheme |
| starting | int, optional | Rank when the business does not export yet (1 = first). Absent = hidden from them |
| exporting | int, optional | Rank when the business already exports. Absent = hidden from them |
| state | two-letter code, optional | Scheme limited to one state. Hidden from other states; shown last when the state is unknown |
| product | `linked`, `linked_if_known`, optional | `linked`: shown only if one of the owner's tariff lines is in `scheme_product` for this scheme. `linked_if_known`: same, but shown anyway when no tariff line is known |
| needs | text | Conditions that cannot be checked from the conversation. Shown on the card after "Applies if". Published as `needs` on every scheme (`GET /v1/schemes`, `catalog/<lang>/schemes.json`); it is not sent for translation yet, so it is English in every language |
| agency_only | bool | Pays councils or institutions, never a business. Never suggested |
| iec | bool | The scheme's own text asks for an Importer-Exporter Code. Published as `needs_iec`; the scheme page then offers its "check your IEC" step |

Ranks are an editorial judgement and have not been reviewed by a trade expert. An expired scheme (`status = 'expired'` or `valid_to` in the past) is never suggested.

### catalog.scheme_version (43 rows)
Every published wording of a scheme. Nothing is edited in place; a change adds a version.

| Column | Type | Meaning |
|---|---|---|
| scheme_slug, version | PK | `scheme_slug` → `scheme.slug` |
| content | jsonb | See keys below |
| verification | text | `primary` (checked against the official text), `secondary` (from a reliable summary), `unverified` |
| verified_at, verified_by | | Who checked and when |
| created_at, created_by | | |

Keys inside `content`:

| Key | Meaning |
|---|---|
| summary | One or two sentences: what the scheme gives |
| benefit | The benefit in detail, with figures |
| eligibility_text | Who can get it, in words |
| eligibility_rules | Optional machine-readable conditions: `{"all":[{"field","op","value"}]}`. Fields in use: `state`, `has_iec`, `has_udyam`, `export_turnover_inr` |
| how_to_apply | Prose |
| portal_url | Where the application is filed |
| lookup | Optional id of a reference list shown with the scheme (→ `lookup.id`) |
| guide | Optional `{prerequisites[], documents[], steps[{title,text,where,fields[{label,help}],link{label,href}}]}` |
| not_published | Details the official sources do not state |
| contact | `{name, phone, email}` of the office to ask |
| sources | `[{title, url}]` |
| team_questions | **Internal. Never show to the public.** Open questions for our own team |

## Products

### catalog.tariff_line (16,023 rows)
India's tariff schedule (ITC-HS) as DGFT publishes it. Downloaded by the ingest service from the source
`dgft-itchs`; how often is `catalog.source.interval_minutes` for that row (10080 = weekly, set in
`data/seed/sources.yaml`). Replaced whole whenever the download differs from the last one.

| Column | Type | Meaning |
|---|---|---|
| code | text, PK | 2 (chapter), 4 (heading), 6 (subheading) or 8 (tariff item) digits |
| description | text | As published, tidied to one line |
| level | int | 2, 4, 6 or 8 |
| seen_at | timestamptz | When this copy was loaded |

Use it to walk the hierarchy. Use `product` to search.

### catalog.product (12,708 rows)
One row per tariff line an exporter can ship under. Rebuilt from `tariff_line` and the scheme rate lists
after every tariff refresh (`make products` rebuilds it by hand).

| Column | Type | Meaning |
|---|---|---|
| hs_code | text, PK | 8-digit Indian tariff item (ITC-HS) |
| description | text | As published. Often meaningless alone: "Of coconut shell", "Other" |
| chapter | text | First 2 digits |
| heading | text | First 4 digits |
| group_title | text | What the line sits under: its heading, then its subheading, shortened: "Wood charcoal (including shell or nut charcoal), whether or not agglomerated > Of shell or nut" |
| search_text | text | `group_title: description`, plus a rate list's fuller wording in brackets where it has one. **Always show or reason over this, not `description` alone** |
| source | text | `dgft-itchs` (in the current tariff schedule, 12,571 rows) or `rodtep-4r` (only in the RoDTEP rate list, whose codes predate later tariff changes, 137 rows) |
| embedding | vector(768) | Meaning of `search_text`, from Sarvam `embeddinggemma-2`. Unit length. HNSW index, cosine |
| embedded_of | text | The `search_text` the embedding was made from; differs from `search_text` when a re-embed is due |
| search_words | tsvector | English word index of `search_text`, generated. GIN index |

A product missing from this table is not in India's tariff schedule as we last downloaded it.

### catalog.scheme_product (11,204 rows)
A scheme covers a product.

| Column | Type | Meaning |
|---|---|---|
| scheme_slug, hs_code | PK | → `scheme.slug`, → `product.hs_code` |
| basis | text | `rate-schedule`: the line is printed in the scheme's official rate list. `chapter`: the scheme covers the whole tariff chapter |
| rate_text | text | As printed: `0.5%`, `Rs 400`, `NIL`. Empty when we hold no rate |
| rate_pct | float, null | The percentage as a number, when the rate is a percentage of export value |
| cap | float, null | Upper limit in rupees per unit |
| uqc | text | The unit the cap or a fixed-rupee rate is per: `Kg`, `mt`, `u`, `m2` |
| lookup_id | text, null | → `lookup.id`: the reference list the rate came from |

Today: `rodtep` × 10,642 lines (`rate-schedule`, with rates) and `rosctl` × 562 lines (`chapter`: every item of chapters 61 to 63; no rates held).
**A scheme with no rows here is not product-specific**: it applies whatever the product, subject to its own conditions.

### catalog.hs_heading (6,842 rows)
| Column | Meaning |
|---|---|
| code, PK | 4-digit heading or 6-digit subheading (HS 2022) |
| description | Its international name |

International wording, used only where `tariff_line` has no name for a heading. Join by prefix: `left(hs_code, 6)` or `left(hs_code, 4)`.

### catalog.lookup and catalog.rodtep_rate
`lookup` is one official reference list; `rodtep_rate` is its rows, exactly as printed.

| lookup column | Meaning |
|---|---|
| id, PK | `rodtep-4r` |
| title, source_title, source_url | What it is and where it was downloaded from |
| effective_from | The date the list took effect (10 Oct 2024) |
| not_applied | **Later official amendments we have not merged.** Tell the user about these when quoting a rate |
| row_count, loaded_at | |

| rodtep_rate column | Meaning |
|---|---|
| lookup_id, entry | PK. `entry` is the serial number in the schedule |
| hs_code, description, uqc, rate_text, rate_pct, cap | Same meaning as in `scheme_product` |

Prefer `product` + `scheme_product` for questions. Use `rodtep_rate` only to show the list as printed.

## Translations

### catalog.translation
The catalogue's prose in each site language, one row per line or sentence of English.

| Column | Type | Meaning |
|---|---|---|
| lang | text, PK | Language code: `hi`, `bn`, `ta`, … |
| source_hash | text, PK | Fingerprint of the English piece. Changing the English makes a new row |
| english | text | The English piece |
| body | text | The same piece in `lang` |
| status | text | `machine` (nobody has read it), `approved` (a reviewer has), `rejected` (shown in English instead) |
| reviewed_by | text, null | Who reviewed it |
| updated_at | timestamptz | |

Only prose is translated: summaries, benefits, eligibility, steps, hints. Scheme names, ministries, web addresses, form field labels and the menu paths in `where` stay English, because the reader has to find those words on the official website. Words in double quotes, web addresses and button names after "click", "select" and similar are protected inside a sentence too; an unreviewed translation that changed one is not published.

What is published is decided at export by `TRANSLATION_REVIEW`: `skip` (current setting) publishes every row except rejected ones; `require` publishes approved rows only. Without review, a language is published only when at least nine tenths of its pieces are translated. Any tool reading this table should treat `machine` rows as unverified.

## Trade names

### catalog.product_alias

Names owners use for their goods that the official wording does not contain, each pointing at where
the tariff classifies those goods. Loaded from `data/seed/aliases.yaml` by `make seed` (the table is
emptied and refilled each time).

| Column | Type | Meaning |
|---|---|---|
| term | text | The name, lower-case: `diya`, `achar`, `coco peat`. Part of the key. |
| target | text | A 4, 6 or 8-digit code prefix. Every `catalog.product` whose `hs_code` starts with it is a candidate. Part of the key. |
| note | text | The reason, for a reviewer. |
| reviewed | boolean | True once a person has checked the mapping. `ALIAS_REVIEW=require` makes search ignore the rest. |

Search matches a term as whole words inside a search phrase or the owner's own message, then adds
up to six lines under each target (closest in meaning first) to the shortlist. The model still
chooses; an alias never puts a line on the page by itself.

```sql
-- where does the tariff put "agarbatti"?
SELECT a.target, p.hs_code, p.description
FROM catalog.product_alias a JOIN catalog.product p ON p.hs_code LIKE a.target || '%'
WHERE a.term = 'agarbatti';
```

## Trade deals

### catalog.deal

One row per page under `/deals/`: the UK, EFTA and EU deals and the how-to page for the certificate
of origin. `content` is the whole page as JSON (`title`, `status` = `in_force` | `signed` | `guide`,
`since`, `glance`, `sections[].points[].text`, `steps[]`, `sources[]`, `not_published[]`, `checked`).
Loaded from `data/seed/deals.yaml`; every row must carry its sources and the date they were checked.

## Guides

| Table | Rows | Columns | Meaning |
|---|---|---|---|
| catalog.guide | 4 | slug PK, position, content jsonb, updated_at | How to register on a government platform. `content`: `{slug, title, summary, verification, guide{prerequisites[], documents[], steps[]}, not_published[], contact, sources[]}`, plus `team_questions[]` (internal) where present |
| catalog.journey | 2 | id PK (`explore`, `grow`), position, content jsonb | The ordered steps for someone not yet exporting, and for someone who already exports |

## Watching official sites

| Table | Meaning |
|---|---|
| catalog.source | A page or list we check on a schedule (`adapter` `dgft_list` for notice pages, `dgft_itchs` for the tariff schedule): `id`, `name`, `url`, `adapter` (parser), `interval_minutes` (240), `enabled`, `last_checked_at`, `last_changed_at`, `last_status`, `consecutive_failures` |
| catalog.source_snapshot | The raw page each time it changed: `source_id`, `fetched_at`, `sha256`, `body` |
| catalog.source_item | One notice or circular found on a source: `source_id`, `external_key` (unique per source), `number`, `item_date`, `title`, `url`, `first_seen_at` |
| catalog.review_item | Something a person must look at: `kind` (`new_notice`, `scheme_change`), `source_item_id`, `scheme_slugs[]`, `title`, `detail`, `status` (`open`, `approved`, `dismissed`), `resolved_at`, `resolved_by` |
| catalog.ingest_run | One run of the checker: counts and `errors` |

Nothing reaches the public site from these tables until a person approves it.

## analytics.event
Usage events: `received_at`, `sid` (random, lives only as long as the browser tab), `lang`, `app`,
`device`, `conn`, `name`, `screen` (path only), `step`, `ts`, `dur_ms`, `props`. No typed or spoken text.
Event names and property keys are limited to a fixed list in `server/internal/events/events.go`.

Since migration 0017 each event also says who sent it:

| Column | Type | Meaning |
|---|---|---|
| visitor | text, null | `usage.visitor.id`, the id in the visitor's cookie |
| addr | inet, null | The visitor's network address |
| device_class | text | `phone`, `tablet`, `desktop`, `bot`, `unknown`, read from the User-Agent by the API. (`device` is what the page reported from the window width) |
| country | text | Two letters, from Cloudflare; empty on a local run |

All four are empty when the page reported that the visitor did not agree (`"consent": false`), when the setting `analytics_visitor_data` is `0`, or when it is `2` and the page did not report agreement. A browser that sends Do Not Track or Global Privacy Control has no events stored at all. `visitor` and `addr` are set to NULL once the event is older than `visitor_retention_days`; the rest of the row stays as a count.

**Personal data. Do not expose this table through a public tool.**

## Visitors and spending (schema `usage`, migration 0017)

Written by `server/internal/visitor` and `server/internal/budget`. **Personal data: never expose these tables through a public tool, and never copy them into a snapshot** (`infra/snapshot.sh` saves `catalog` and `app` only). What a visitor is told about this is drafted in [PRIVACY-DRAFT.md](PRIVACY-DRAFT.md).

### usage.visitor
One row per browser that used a paid feature or sent analytics. It holds the **latest** address and device description; earlier ones are overwritten, not kept. Deleted when `last_seen` is older than `visitor_retention_days`.

| Column | Type | Meaning |
|---|---|---|
| id | text, PK | 22 random characters; the value inside the signed cookie `ineuro_vid` |
| first_seen, last_seen | timestamptz | |
| addr | inet | The visitor's address as received: the socket's on a local run, the one the Cloudflare Worker reports when `TRUST_PROXY` is set |
| no_track | boolean | The browser sent Do Not Track or Global Privacy Control. Every column below is then empty: only the id and address are kept, for the budget |
| user_agent | text | The browser's User-Agent, at most 300 characters |
| device_class, os, browser | text | Read from `user_agent` in code (`visitor.ParseUA`): `phone` / `tablet` / `desktop` / `bot` / `unknown`; `Android`, `iOS`, `Windows`…; `Chrome`, `Safari`… |
| accept_language | text | The browser's `Accept-Language` header |
| country, region, city | text | Where Cloudflare places the address. Empty on a local run |
| asn, network | bigint, text | The number and name of the internet provider the address belongs to |
| screen_w, screen_h, viewport_w, viewport_h | int, null | Sent by the website's tracker (`client` in the `/e` body) |
| device_memory | real, null | `navigator.deviceMemory`, in GB |
| conn | text | `slow-2g`, `2g`, `3g`, `4g` or empty |
| timezone | text | An IANA name such as `Asia/Kolkata` |

Nothing else is collected about a device. There are no coordinates and no postal code.

### usage.ledger
One row per paid request that cost something. **Never any text or audio.**

| Column | Type | Meaning |
|---|---|---|
| at | timestamptz | When the request ended |
| day | date | The day **in India (IST)**; the daily caps count by it |
| visitor | text, null | `usage.visitor.id`. NULL for a request without a cookie (only the lookup's meaning-search), and after the retention period |
| addr | inet, null | The visitor's address. NULL after the retention period |
| addr_key | text, null | What the per-address cap counts by: the IPv4 address, or the /64 network of an IPv6 address (one phone or home line holds a whole /64). NULL after the retention period |
| route | text | `intake` (sentence search), `voice`, `translate`, `speak`, `lookup` (the product lookup's paid search by meaning) |
| device_class | text | As in `usage.visitor`; empty for a browser that asked not to be tracked |
| microcredits | bigint | Estimated cost in millionths of a Sarvam credit. 1 credit = ₹1, so 1,000,000 = ₹1 |

The cost is an estimate made in code from what was sent (audio seconds, characters, tokens) and the price table in `server/internal/budget/prices.go`. Sarvam's invoice is the truth.

### The caps and the other settings (app.setting)

`app.setting` holds `key` → whole number. Defaults live in code; a row exists only for a value an administrator changed (`PUT /admin/settings/{key}`). `0` turns a cap off.

| Key | Default | Meaning | Served by `GET /v1/settings` |
|---|---|---|---|
| budget_visitor_credits | 5 | Credits one visitor may use in total. "In total" means over the rows that still name them, so over the retention period | yes |
| budget_address_daily_credits | 50 | Credits one address (`addr_key`) may use in a day | no |
| budget_site_daily_credits | 200 | Credits the whole site may use in a day | no |
| visitor_retention_days | 90 | Days before a visitor is deleted and `visitor`, `addr`, `addr_key` are blanked on events and ledger rows. Also the cookie's lifetime. 1 to 400 | no |
| analytics_visitor_data | 1 | `1`: events name the visitor unless the page reports a refusal. `2`: only when the page reports agreement. `0`: never | yes |
| price_stt_minute | 490 | Price estimates, in **thousandths** of a credit: a minute of speech to text | no |
| price_chat_input_mtok | 10000 | …a million tokens sent to the chat model | no |
| price_chat_output_mtok | 25000 | …a million tokens written by it | no |
| price_translate_kchar | 2000 | …a thousand characters translated | no |
| price_tts_kchar | 3000 | …a thousand characters read aloud | no |
| price_embed_mtok | 2000 | …a million tokens embedded | no |
| voice_silence_ms, voice_no_speech_ms | 2000, 8000 | Voice input timings (migration 0014) | yes |

### How a cap is checked

A request to a paid route is refused before it starts when a cap is already reached: the visitor's own first, then the address's, then the site's. Inside the request each call to Sarvam first holds its estimated cost against all three; a call that would pass a cap is not made. A call counts when it succeeded, and also when the visitor closed the connection while it was running (Sarvam had been sent the work by then, and hanging up must not be a way to spend for nothing); a call that failed or ran out of time does not. The ledger row is written when the request ends. Holds live in the API's memory, so the count is exact for one running API.

A refusal is **HTTP 402** with this body (the website shows `message` or its own words for `scope`):

```json
{"error":{"code":"budget_exhausted","scope":"visitor","message":"This browser has used up its free allowance for voice, sentence search, translation and read-aloud. Typing a product name still works.","retry_at":null}}
```

`scope` is `visitor`, `address` or `site`. `retry_at` is the next midnight in India (RFC 3339, UTC) for `address` and `site`, and `null` for `visitor`. Routes that cost nothing (`/v1/plan`, `/v1/schemes`, `/v1/settings`, `/v1/iec`, and the lookup, whose paid step is skipped instead) are never refused. Full contract for the website: [DEPLOY.md](DEPLOY.md), "For the website team".

### Queries

Today's spending by route (what `GET /admin/budget` shows):
```sql
SELECT route, count(*) AS requests, round(sum(microcredits) / 1e6, 4) AS credits
FROM usage.ledger WHERE day = (now() AT TIME ZONE 'Asia/Kolkata')::date GROUP BY 1 ORDER BY 3 DESC;
```

Spending per day, by kind of device (no personal data in the answer):
```sql
SELECT day, device_class, count(*) AS requests, round(sum(microcredits) / 1e6, 2) AS credits
FROM usage.ledger GROUP BY 1, 2 ORDER BY 1 DESC, 4 DESC;
```

Visitors by country and device over the last week:
```sql
SELECT country, device_class, count(*) FROM usage.visitor
WHERE last_seen > now() - interval '7 days' AND NOT no_track GROUP BY 1, 2 ORDER BY 3 DESC;
```

Everything held about one visitor, and deleting it: use `GET /admin/visitors/export` and `DELETE /admin/visitors` rather than SQL, so the three tables are handled together.

## Queries that answer common questions

The live wording of every scheme:
```sql
SELECT s.slug, s.name, s.category, s.status, s.valid_to,
       v.content - 'team_questions' AS content, v.verification
FROM catalog.scheme s
JOIN catalog.scheme_version v ON v.scheme_slug = s.slug AND v.version = s.current_version;
```

Products closest in meaning to a phrase. Embed the phrase first with `embeddinggemma-2`, prefixed
`task: search result | query: `, and pass the vector as `$1`:
```sql
SELECT hs_code, search_text, 1 - (embedding <=> $1::vector) AS similarity
FROM catalog.product
WHERE embedding IS NOT NULL
ORDER BY embedding <=> $1::vector
LIMIT 8;
```
Search by words as well, and merge: meaning finds "coir pith" for "coco peat", words find the "T-shirts"
lines for "t-shirt" when the embedding ranks raw cotton closer.
```sql
SELECT hs_code, search_text FROM catalog.product
WHERE search_words @@ plainto_tsquery('english', $1) LIMIT 10;
```

Similarity scores sit in a narrow band (about 0.65 to 0.90), so **do not cut on a threshold**. Take the
nearest lines and judge them by reading `search_text`: "cocoa" and "coconut" lines can score within 0.03.

Products similar to a known product:
```sql
SELECT o.hs_code, o.search_text
FROM catalog.product p, catalog.product o
WHERE p.hs_code = $1 AND o.hs_code <> p.hs_code
ORDER BY o.embedding <=> p.embedding
LIMIT 8;
```

Which schemes cover a product, and at what rate:
```sql
SELECT s.slug, s.name, s.status, sp.basis, sp.rate_text, sp.cap, sp.uqc
FROM catalog.scheme_product sp JOIN catalog.scheme s ON s.slug = sp.scheme_slug
WHERE sp.hs_code = $1;
```
Add the schemes that have no `scheme_product` rows at all: they are not tied to any product.

Every product under a heading:
```sql
SELECT hs_code, search_text FROM catalog.product WHERE heading = '0801' ORDER BY hs_code;
```

Official notices seen in the last 30 days about a scheme:
```sql
SELECT i.item_date, i.number, i.title, i.url
FROM catalog.source_item i
WHERE i.first_seen_at > now() - interval '30 days'
  AND EXISTS (SELECT 1 FROM catalog.scheme s, unnest(s.watch_keywords) k
              WHERE s.slug = $1 AND i.title ILIKE '%' || k || '%')
ORDER BY i.item_date DESC;
```

## Rules for any tool built on this

1. Quote rates, codes and scheme wording only from these tables, never from a model's memory.
2. When quoting a RoDTEP rate, check `lookup.not_applied` and say if amendments are pending.
3. Strip `team_questions` from any `content` before it leaves the server.
4. Say "may qualify". The tables record what a scheme covers, not whether a given business is eligible.
5. `scheme.status = 'expired'` or a past `valid_to` means the scheme no longer applies.
6. Never read `usage.*` or `analytics.event` for a public answer: they hold addresses, cookie ids and device descriptions. Totals without names come from `GET /admin/budget` and `GET /admin/analytics/summary`.


## catalog.deal_tariff (migration 0015)

What a trade deal does to the duty on each product in the importing market, read from the deal's own published tariff schedule. Loaded by `make deal-tariff` (`ingest deal-tariff eu`); the schedule's address is the `tariff` entry of the deal in `data/seed/deals.yaml`. Today only the EU deal is loaded (9,736 lines).

| Column | Type | Meaning |
|---|---|---|
| deal | text, PK | `catalog.deal.slug`, e.g. `eu` |
| code | text, PK | The importing side's 8-digit line (EU CN 2022) |
| hs6 | text, generated | First six digits. Indian lines in `catalog.product` meet these lines here, not at 8 digits |
| description | text | As printed in the schedule. Often only "Of cotton" or "Other": read it with the 4-digit name in `catalog.hs_heading` |
| base_rate | text | Duty before the deal, as printed (`12`, `12.8 + 176.8 EUR/100 kg`). This is the normal rate, not a GSP rate |
| base_pct | numeric, null | The same as a number when it is a plain percentage |
| category | text | Staging category as printed (`A`, `B5`, `GSP-B7`, `TRQ-EU Steel`). A code the schedule splits in two carries both, joined by " / " |
| outcome | text | `free_now` (zero from the day the deal starts), `staged` (equal yearly steps to zero), `partial` (cut, not to zero), `quota` (lower rate within a quota only), `excluded` |
| free_year | int | Year of the deal in which duty reaches zero: 1 = the day it starts, 4, 6 or 8 for staged lines, 0 = never or quota only |

## catalog.deal_trade (migration 0015)

What the importing market bought of each 6-digit product in one year. For the EU: Eurostat Comext dataset DS-045409, EU27 imports, in euros. Loaded with the schedule.

| Column | Type | Meaning |
|---|---|---|
| deal, hs6, year | PK | |
| from_india | bigint | Imports from India |
| from_all | bigint | Imports from all suppliers outside the market |
| loaded_on | date | The day the figures were read; Eurostat asks for it in the source line |

`catalog.DealGainFor(deal, codes)` sums both tables for a business's own product codes; the intake answer carries the result as `deals` when a line with a duty today falls to zero. The website reads `catalog/deals/<deal>-tariff.json`, written by `make export`.

`GET /v1/deals/{deal}/lookup?q=` (`catalog.DealLookup`) answers the lookup box on that page: a code, then a trade name from `catalog.product_alias`, then the words in `catalog.product` and in the schedule, then (only if nothing matched and a language-service key is set) closeness in meaning. Each product line in an intake answer also carries `deals` when its duty falls to zero.

With `words=1` (`GET /v1/deals/eu/lookup?q=cotton+t-shirts&words=1`) the closeness-in-meaning step is never used, whether or not a key is set, so the request can never cost anything and `by` is never `meaning`. The home page's product picker always sends it. The answer's shape is the same.

## catalog.action (migration 0016)

The steps a plan can show under "Your next steps". Loaded from `data/seed/actions.yaml` by `make seed`, which empties and refills the table, and published by `make export` as `catalog/en/actions.json` (`{"actions": [...]}`, in file order).

| Column | Type | Meaning |
|---|---|---|
| id | text, PK | Lower-case letters, digits and dashes. Never renamed or reused: ticks on people's devices are stored under it |
| position | int | Order in the seed file. Within a stage this is the order shown |
| content | jsonb | `{id, stages[], scheme?, title, text, link{label, href}}` (`catalog.Action`) |

| `content` key | Meaning |
|---|---|
| stages | Who sees the step: `not_exporting`, `exporting`, or both |
| scheme | Optional scheme slug. The step applies only while that scheme is current and fits the business |
| title, text, link.label | Wording for the reader. Translated with the rest of the catalogue when `make translate-catalog` is next run; until a language has it, that language has no `actions.json` and the website shows the English file |
| link.href | One page inside the site, without the language prefix (`guides/dgft-account`, `schemes/rodtep/list`, `deals/eu`) |

`make seed` refuses the file when an id repeats or has other characters, a stage is missing or unknown, `title`, `text` or `link` is missing, `link.href` is not a path inside the site, a `guides/…`, `schemes/…` or `deals/…` target or the `scheme` does not exist, or a stage has fewer than three steps without `scheme` (a plan shows three).

## catalog.licence, licence_product, notice_product (migration 0018)

What a product needs before it can be exported, beyond the IEC. `catalog.licence` is loaded from `data/seed/licences.yaml` by `make seed` (emptied and refilled) and published by `make export` as `catalog/en/licences.json`. Only rules read at an official source are in the file; each row names that source and the day it was read.

| Table | Column | Meaning |
|---|---|---|
| licence | id, PK | Never renamed or reused: "I have this" ticks on people's devices are stored under it |
| | position | Order in the seed file, which is the order shown |
| | need | `law` (cannot export without it), `buyer` (asked for by the importing country), `benefits` (only to claim scheme benefits), `policy` (no licence: the export rule changes often) |
| | content | `{id, need, name, body, text, products[], watch[]?, link{label,url}, check{label,url}?, relay?, source{title,url}, checked}` (`catalog.Licence`). `relay` names an official lookup the page can run itself (ARCHITECTURE.md, "Official lookups run from our page"); it needs `check`, which stays as the fallback link. Allowed today: `drug-licence` |
| licence_product | licence_id | → `licence.id`, cascade |
| | hs_prefix | → `tariff_line.code` (2, 4, 6 or 8 digits). The licence is for every code that starts with it. The foreign key is checked at commit, because the tariff refresh deletes and reloads `tariff_line` in one transaction: **a refresh that drops a code still named here fails** until `licences.yaml` is corrected |
| notice_product | source_item_id | → `source_item.id`, cascade: a DGFT notice whose title says "export policy" |
| | hs_prefix | The code the notice is about: printed in its title ("HS Code 1101", "HSN 1006", "Chapter 12"), or a product of the policy row whose `watch` word is in the title. No foreign key: a notice can name a code that has left the schedule |
| | licence_id | → `licence.id`, null when the code was printed in the title |

`notice_product` is rebuilt whole from the titles by every seed and whenever the watcher stores a new notice (`dgft-notifications` is checked daily). A notice that has a row in `notice_note` is linked by that row's `codes` in place of the codes its title suggests.

### catalog.notice_note (migration 0019)

What a DGFT notice about export policy decided, in plain words, read by hand from the notice itself. Loaded from `data/seed/notices.yaml`, emptied and refilled by each seed. The plan shows `says` in place of the notice's title.

| column | meaning |
|---|---|
| number, item_date | primary key: the notice as DGFT lists it |
| source_item_id | → `source_item.id`, unique, set null on delete. Filled whenever the links are rebuilt, so a note written before its notice was seen is joined when the notice arrives |
| status | the export policy of the goods after the notice: `free`, `free_with_conditions`, `restricted`, `prohibited`, `mixed`, `other` |
| says | one or two plain sentences, 20 to 320 characters |
| codes | the tariff codes the notice prints (our own reading where it prints none; the seed file says so) |
| replaced_by | the number of a later notice that replaced this one for the same goods. A replaced notice is not shown |
| checked | the day the notice was read |

### catalog.notice_note: where to look, and what to do (migration 0021)

Two columns added to `catalog.notice_note`, both from `data/seed/notices.yaml`:

| Column | Type | Notes |
|---|---|---|
| `look` | text, at most 70 characters | Where in the notice the decision is printed ("Page 1 table, column 'Revised Policy'"). Shown in small print beside the link to the notice, so a reader can confirm our sentence at the source |
| `conditions` | text[], at most 3 | Only when the notice makes the export depend on something the exporter must do: one short sentence for each thing |

Policy rows of `data/seed/licences.yaml` carry the same two fields (`look`, `conditions`) in their JSON content, and their `source.url` is the notice itself where there is one. Both travel on each fact of `catalog.export_position` (`look`, `do`).

A licence row with `when: restricted` and no products (today: `export-authorisation`) is not tied to tariff codes. The plan adds it for every product whose reconciled position is Restricted, and marks it "some kinds" when only a narrower fact restricts.

### catalog.notice_text (migration 0022): a notice's PDF, read on this machine

One row for each notice linked to products whose PDF has been read. Filled by every ingest run (up to 10 notices a run, newest first) and by `ingest read`; the reader is `server/internal/pdfread`.

| Column | Type | Notes |
|---|---|---|
| `source_item_id` | bigint PK | FK to `catalog.source_item`, removed with it |
| `text` | text | The notice as compact text: `[page N]` markers, paragraphs as lines, tables as pipe rows with every cell in its row and column (rebuilt from the ruled lines of the page, tables that run over a page break joined). Words the OCR was unsure of, and words standing on pen ink, are wrapped as `[?: ...]` |
| `pages`, `pages_unread` | int | Pages in the PDF, and how many could not be read |
| `method` | text | `text` (every page had a usable text layer) or `ocr` |
| `doubtful`, `confidence` | int, real | Words marked unsure; mean OCR confidence 0-100 |
| `read_at` | timestamptz | |

How a page is read: the PDF's text layer when it has a real one; otherwise the page is rendered, levelled, and read by a local OCR program (Indra OCR, with tesseract as fallback). A scanner's own hidden OCR layer is not trusted. The text is never shown to a visitor and decides nothing by itself: the sentence a plan shows comes from `data/seed/notices.yaml`. It exists so that the sentence is written from text, by a person or later by a language model, instead of from page images. Handwritten notice numbers and dates are the weak point of OCR; the number and date of a notice are taken from DGFT's list (`catalog.source_item`), not from this text. Public documents only; no personal data.

### catalog.export_position (migration 0020): the facts about a product, reconciled

Facts about the export of one product come from different places: our own rule rows (`licence` with `need = 'policy'`, each with a `status`), and DGFT's notices, read (`notice_note`) or not yet. Shown side by side they can repeat or contradict each other. So they are reconciled once, when they are loaded, and the result is saved here: one row for each six- and eight-digit code of the schedule that any fact is about. The plan's box, its "Prepare your product" part and its "no licence of its own" sentence all read this table, so they cannot disagree.

| column | meaning |
|---|---|
| code | primary key: six or eight digits |
| status | `free`, `free_with_conditions`, `restricted`, `prohibited`, `varies` (it depends on the exact kind), or empty when nothing read says whether the goods may be exported |
| content | `{"facts": [...], "pending": [...]}`: the reconciled facts, the one that decides first, and the notices nobody has read yet (`catalog.ExportFact`) |

Rebuilt whole by every seed and whenever the watcher stores a new notice. The rules are in `server/internal/ingest/reconcile.go`, a pure function with a test for each:

1. A notice a later one replaced is not a fact about today.
2. A rule row is our summary of the notices about its goods up to the day it was checked: such a notice is folded into the row. A read notice about a narrower group of goods that says something different is the more exact fact and is kept. A notice newer than the row is shown before it and filed for review.
3. A notice nobody has read never sets the status; if recent it is kept as pending.
4. A fact for a wider group of goods covers the whole product; one for a narrower group covers some kinds of it, unless it names every item the product has.
5. The most specific fact about the whole product decides, the newest when two are equally specific. If a narrower fact says something else the status is `varies`.
6. Two facts about the same goods and day that disagree: the stricter is used and the disagreement is filed.

Disagreements the rules cannot settle are filed in `review_item` with `kind = 'rule_conflict'`.

A new notice has no row until someone reads it: the plan then shows its title and asks the reader to read it. Most notices are scanned pages, so reading one needs a person or a model that reads images; the watcher files each new notice in `review_item`. The codes in `licence_product` are our own reading of each rule: no official list maps these rules to tariff codes.

```sql
-- what a product needs
SELECT l.id, l.need, l.content->>'name' FROM catalog.licence l JOIN catalog.licence_product lp ON lp.licence_id = l.id
WHERE left('09041110', length(lp.hs_prefix)) = lp.hs_prefix ORDER BY l.position;
-- notices about a product's export policy in the last year
SELECT i.item_date, i.number, i.title, i.url FROM catalog.notice_product np JOIN catalog.source_item i ON i.id = np.source_item_id
WHERE left('100630', length(np.hs_prefix)) = np.hs_prefix AND i.item_date >= current_date - interval '12 months' ORDER BY i.item_date DESC;
```

## POST /v1/plan

What the plan page shows for one business. Built by `server/internal/plan` from stored data and fixed rules: no model and no language service is called, and nothing in the answer is prose (the website holds the sentences). Limit: 60 requests a minute per address; body up to 4 KB.

Request: `{"stage": "not_exporting", "codes": ["610910"], "state": "TN", "lang": "en"}`

| Field | Rule |
|---|---|
| stage | `exporting`, `not_exporting` or `no_business` |
| codes | Up to 6 strings of 6 digits (a product) or 8 (an Indian tariff line). At least one, unless the stage is `no_business`, where the list is ignored |
| state | `""` or one of the 36 two-letter codes (`intake.KnownState`) |
| lang | Accepted and not used |

Errors are plain text: 400 `bad request`, `bad stage`, `bad codes` or `bad state`; 429 `too many requests`; 503 `unavailable`. A well-formed code that is in no table is not an error.

| Answer field | Built from |
|---|---|
| as_of | The `checked` date of the EU deal in `catalog.deal`, as `YYYY-MM-DD`; if that cannot be read as a date, the newest `loaded_on` in `catalog.deal_trade` |
| deal | `{id, title, status, since, checked}` from `catalog.deal` for `eu`, the only deal with a loaded schedule |
| products[] | One per distinct six digits, in request order: `{code, hs6, name, heading}`. Names come from `catalog.hs_heading` (six and four digits), `""` when unknown |
| insights[] | One per product: `{id: "eu:<hs6>", deal, hs6, market, duty}`. `market` is the newest year in `catalog.deal_trade`: `{from_all, from_india, share_pct, year, currency: "EUR", read_on}`, or `null` when there is no row or `from_all` is 0. `duty` is described below |
| actions[] | The first three rows of `catalog.action` for the stage that apply: `{id, scheme?, ends_on?}`. Ids only; the wording is in `actions.json` |
| schemes[] | `intake.ChooseSchemes` (at most 6) over the schemes that are current: `{slug, status, valid_to, for_product}` |
| help[] | The `contact` of those schemes, one entry per distinct phone and email, first three: `{name, phone, email, schemes[]}` |
| caveats[] | Ids of the warnings that fit the first product: `not_in_force` (while the deal is only signed), `normal_rate`, `rivals_zero`, `not_an_order` when its duty is cut; `figures_only` otherwise |
| licences[] | What the products need before export, beyond the IEC: `{id, need, hs6[]}` for each `catalog.licence` row whose `licence_product` codes cover a product. Wording is in `licences.json` |
| notices[] | At most five DGFT notices of the last 12 months about the products' export policy (`catalog.notice_product`), newest first: `{number, date, title, url, hs6[]}` |

For stage `no_business` the answer has `as_of` and `deal`, and every list is empty.

**Current schemes.** A scheme is current when `status` is not `expired` and `valid_to` is empty or not before today in India. The others are dropped before matching, so they appear in neither `schemes`, `actions` nor `help`.

**The business given to the matching rules.** Sells goods; exports `yes` for stage `exporting`, otherwise `no`; the request's state; one product of its own whose lines are every `catalog.product` row that equals an eight-digit code or starts with a six-digit one, with their `scheme_product` links (`catalog.LinesUnder`). A step with `scheme` applies when `intake.FitSchemes` (the same rules without the limit of six) lists that scheme.

**duty** (`catalog.DutyOf`, over every `catalog.deal_tariff` line under the six digits): `{outcome, listed_min, listed_max, listed_text, free_year, lines, day_one, some_other}`.

A `free_now` line counts as "day one" unless its `base_pct` is 0, in which case it is already at zero and decides nothing. The outcome is the first of these that holds:

| outcome | When | Lines that decide it |
|---|---|---|
| no_line | No line at all | none |
| staged | Any staged line | the day-one and staged lines |
| free_now | Any day-one line | the day-one lines |
| partial | Any partial line | the partial lines |
| quota | Any quota line | the quota lines |
| excluded | Any excluded line | the excluded lines |
| already_zero | Every line is already at zero | none |

`lines` counts every line; `day_one` the day-one lines. For `free_now` and `staged`, `free_year` is the largest among the deciding lines and `some_other` says a partial, quota or excluded line is also there. `listed_min` and `listed_max` are the smallest and largest `base_pct` of the deciding lines, or both `null` unless every one is a plain percentage. `listed_text` is `base_rate` as printed when every deciding line prints the same one, otherwise `""`. This is the EU's normal rate, not what Indian goods pay today under GSP.

## POST /v1/intake: `state` and `exports_already`

The intake answer carries two facts the plan page would otherwise ask for. Both come from the single model call the intake already makes; there is no second call, and the prompt and its schema are unchanged.

| Field | Value |
|---|---|
| state | The two-letter code when the owner named a state or union territory we know (`intake.StateCode`, then `intake.KnownState`), otherwise `""` |
| exports_already | `yes`, `no` or `unknown`. Anything else the model returns becomes `unknown` |

Both are set whether or not `is_business` is true. `journey` (`grow` when `exports_already` is `yes`) stays for the older search page.
