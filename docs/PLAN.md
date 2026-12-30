# MVP plan: InEuro, a trade-deal guide for Indian SMBs

Status: draft 4, 27 Dec 2026. Built so far: local stack, database, ingest change detection for DGFT, catalogue seed, API, analytics intake, web shell. Sources for every fact are in [RESOURCES.md](RESOURCES.md).

## 1. Findings that shape the scope

1. **The India–EU FTA is signed (16 Dec 2026) but not in force.** Provisional application is expected around mid-2027. No exporter can claim an EU preferential tariff today.
   So for the EU the app says "get ready": what the deal will give the business (tariff cut on their product, timeline) and what to do now.
   v0.1 also covers the two European deals already in force, India–EFTA (Switzerland, Norway, Iceland, Liechtenstein) and India–UK, where benefits are claimable today.
2. **Nearly all usable schemes are general export schemes, not EU-specific.** Nothing the government has announced is exclusive to the EU deal.
   The most EU-relevant one is TRACE (reimburses testing and certification costs for MSMEs), under the Export Promotion Mission (EPM).
3. **Scheme data changes fast.** RoDTEP and RoSCTL both expire on 31 Dec 2026 unless extended; EPM guidelines were amended three times in 2026. This is the case for the refreshed local database.
4. **Filing is guided, not automated, in the first release.** Almost every application is portal-only, so the app prepares every field value and walks the user through the portal (section 8).
   DGFT does have official APIs for certificates of origin and eBRC; those are a later option.
5. **Most sources have no API.** DGFT is HTML tables plus PDFs; tariff schedules are PDFs; myScheme and Indian Trade Portal block automated access. Ingestion is scrape, parse, extract, review.
6. **Sarvam covers the whole language pipeline,** including embeddings and PDF parsing, but language coverage differs per API (section 4).

## 2. User journey (MVP)

1. **Tell us about your business.** Type or speak in any of 23 languages. The app shows back what it understood, in the user's language.
2. **Confirm your profile.** A short card: what you make, product codes (HS) we guessed, state, size, whether you already export, registrations you hold. The user corrects by tap or voice.
3. **See what the Europe deals mean for you.** Per product and market (EU, UK, EFTA): duty today, duty under the deal, whether it is claimable now or from when, and the origin rule to meet.
4. **See what you can get.** Schemes ranked by fit, each with: benefit in rupees where computable, why you qualify, what is missing, deadline, and source link with "last checked" time.
5. **Get ready.** One checklist merging India-side registrations (IEC, RCMC, AD code, Udyam…) and EU-side compliance for the product (CE, REACH, CBAM, EUDR, food limits…).
6. **Apply.** The app gives a filing sheet per application: each portal field in order, with the value to paste and a copy button. Values come from uploaded documents if the user chooses to upload; otherwise the app says which documents to keep at hand.
7. **Ask anything.** Voice or text Q&A grounded in the scheme database, answering in the user's language with citations.

Out of scope for v0.1: payments, CA/agent marketplace, filing on the user's behalf, import-side guidance.

## 3. Architecture

```
Static web app (Next.js export) + catalogue JSON, on a CDN
   |  HTTPS / SSE (personal requests only)
api service (Go) ───────────── Sarvam (STT, translate, chat, TTS, Doc AI)
   |  user tables: read/write          
   |  catalogue: read only
PostgreSQL + pgvector ── Object storage (user documents, raw snapshots, published catalogue)
   |  catalogue: read/write
   |  user tables: no access
ingest service (Go) ────────── gov / EU sites, Sarvam (Doc AI, chat, translate, embeddings)
   runs every 4 hours, then exits
```

Two services built from one Go module, plus static files:

| Part | What it does | Runs as |
|---|---|---|
| Web | Next.js static export, PWA. Catalogue pages are pre-built HTML per language | CDN, no server |
| `api` | Intake, matching, filing sheets, assistant, document vault, admin review, analytics intake | Small always-on instance (or scale-to-zero) |
| `ingest` | Scheduler, scrapers, PDF parsing, extraction, diffing, translation, embedding, publishing | Scheduled job every 4 hours; costs nothing between runs |

Why split them:

- **Speed.** Scraping and extraction never compete with user requests for CPU, memory or database connections.
- **Security.** Each service gets its own database role. `ingest` fetches untrusted pages from the internet and cannot read any user data. `api` holds user data and cannot write the catalogue except through the admin review path.
- **Cost.** `ingest` is a short job, not a running server.
- **Robustness.** A broken scraper or a bad deploy of `ingest` cannot take the app down; users keep seeing the last published catalogue.

| Layer | Choice | Why |
|---|---|---|
| Frontend | Next.js (TypeScript) static export, Tailwind, PWA | Served from a CDN; no Node server to run, pay for or secure |
| Backend | Go: `net/http` + chi, pgx + sqlc, goose migrations | Small memory footprint, fast cold start, strong concurrency for parallel Sarvam calls |
| Jobs | River (Postgres-backed queue). `ingest` runs the catalogue queue; `api` runs a small queue for user document extraction | No Redis; the two queues keep user data out of `ingest` |
| Database | PostgreSQL 16 + pgvector, hosted in India | One store for relational data, JSON rules, vectors and queues |
| Files | S3-compatible (MinIO locally), India region | Separate buckets: private user documents, raw snapshots, public catalogue |
| Scraping | `net/http` + goquery; excelize for TARIC Excel | DGFT pages are server-rendered; PDFs go to Sarvam Doc AI |
| Sarvam | Thin REST client written in-house; chat and embeddings are OpenAI-compatible | A handful of endpoints; no dependence on an SDK |
| Local run | Docker Compose: api, ingest, db, minio (web runs with `next dev`) | The same images deploy anywhere |

**Why not FastAPI, and why Go rather than Rust or Next.js alone.**

- FastAPI was a convenience pick (the Sarvam SDK is Python). Nothing in the product needs Python.
- Next.js alone cannot do the job: the 4-hourly ingestion needs a long-running worker, which serverless Next.js hosting does not provide.
  Since a second process is needed anyway, making it the whole backend lets the frontend be static files.
- The backend's work is waiting on Sarvam and Postgres, so language speed barely moves response time. What the language does change is memory, cold start and operational surface, and Go wins those against Python and Node.
- Rust would be slightly leaner still, but costs noticeably more development time for no user-visible gain on this workload. Go is the better trade.

**Where cost goes.** Compute is one small instance plus a short scheduled job. Page speed is covered in section 11. The variable cost is Sarvam usage, controlled by: calling it at ingest only when a source changed, caching translations and embeddings by content hash, and per-user rate limits.

**Security.**

- `api` is the only public server; the Sarvam key and database are never reachable from the browser.
- Separate database roles and buckets per service, as above. `ingest` has outbound internet access; `api` can reach only Sarvam and storage.
- Distroless container, non-root, no shell.
- Phone-OTP sessions in HttpOnly cookies; strict CORS; per-IP and per-user rate limits.
- User data handling follows section 9.
- All SQL through sqlc-generated parameterised queries; all request bodies validated against typed structs.
- Fetched government pages and uploaded documents are treated as untrusted text when passed to the model: they can never change eligibility rules without review.

Go packages (one per concern; they talk through interfaces). `ingest` is used only by the ingest service; the rest by `api`; `sarvam` and `catalog` by both:

- `sarvam` – the only code that calls Sarvam. Retries, rate limiting, cost logging, response caching.
- `intake` – speech and text to a structured business profile.
- `catalog` – schemes, compliance items, tariff lines, versions, search.
- `ingest` – source adapters, change detection, extraction, review queue.
- `match` – eligibility rules, ranking, explanations.
- `apply` – document vault, field extraction, filing sheets.
- `assistant` – grounded Q&A.
- `privacy` – consent records, data export, correction, erasure, retention jobs.
- `events` – analytics intake and rollups.

## 4. Sarvam API map

| Step | API | Model | Notes |
|---|---|---|---|
| Voice input | `POST /speech-to-text` | `saaras:v4` | 23 languages, auto-detect, 30 s per clip. Browser records WebM/Opus, backend forwards. Call twice: `transcribe` (show the user their words) and `translate` (English for processing) |
| Long or live voice | Realtime WebSocket STT | `saaras:v4` | Later; needs 16 kHz PCM relayed through the backend |
| Typed input language | `POST /text-lid` | – | 11 languages only; fall back to the chat model for others |
| Profile extraction | `POST /v2/chat/completions` | `sarvam-105b` | `response_format` JSON schema, strict. 128K context |
| Conversation / Q&A | same | `sarvam-105b-conversations` | 32K context, no reasoning, faster. Tool calling for catalog lookups |
| Output translation | `POST /translate` | `sarvam-translate:v1` | 22 languages + English, 2,000 chars per call, so chunk and cache |
| Read-aloud | `POST /text-to-speech` | `bulbul:v4-flash` | 11 languages only; hide the button for the rest |
| Search vectors | `POST /v2/embeddings` | `embeddinggemma-2` | 768-dim; add the document/query prefixes ourselves. Indian-language quality unpublished, so embed English text |
| Government PDFs | Doc AI Parse | `sarvam-vision-v1` | 20 pages per request; chunk long PDFs. Tables preserved |
| User documents | Doc AI Extract | `sarvam-vision-v1` | Schema-driven fields with confidence, for IEC, Udyam, GST certificates |

**Language strategy.** English is the canonical internal language: catalog, rules, embeddings and LLM reasoning are all in English.
Input is translated in, output is translated out and cached by (content hash, language).
For the 10 Indian languages the 105B model handles natively, conversational replies are generated directly in that language.

Known quirks: Odia is `od-IN` on REST but `or-IN` on realtime. `Authorization: Bearer` does not work for Doc AI, so the client always sends `api-subscription-key`.

## 5. Data model

Core tables (all with `created_at`, `updated_at`):

- `source` – name, URL, adapter, cadence, robots/licence note, last fetch status.
- `source_snapshot` – source, fetched_at, content hash, storage key, ETag. Immutable.
- `scheme` – slug, name, administering body, category, status (`active`, `expiring`, `expired`, `announced`), valid_from, valid_to, current version.
- `scheme_version` – full structured content: benefit, eligibility rules (JSON), documents required, how to apply, portal URL, source citations, `verified_at`, `verified_by`. Append-only.
- `compliance_item` – India-side registrations and EU-side requirements; side, applies-to rules (HS ranges, sectors), issuing body, portal, typical time and cost.
- `trade_agreement` – name, partner, status, signed/in-force dates.
- `tariff_line` – agreement, HS code, base rate, staging category, rate by year, product-specific origin rule.
- `hs_code` – ITC(HS) code, description, embedding.
- `rodtep_rate` – HS code, rate, cap, validity.
- `chunk` – text chunks of scheme versions and guidelines with embeddings, for retrieval.
- `translation_cache` – content hash, language, text.
- `business_profile` – products, HS codes, sector, state, district, Udyam class, turnover band, export status, registrations held, target markets, preferred language.
- `document` – user upload, type, extracted fields, confidence.
- `form_template` – per scheme or registration: the portal's fields in order, with label, help text, which profile or document field supplies the value, and portal step.
- `application` – profile, form template, status, filled fields, missing items.
- `review_item` – proposed catalog change awaiting human approval, with diff.
- `ingest_run` – per run: sources checked, changes found, errors, cost.
- `consent` – user, purpose, notice version and language shown, given/withdrawn timestamps. Append-only.
- `privacy_request` – access, correction, erasure or grievance; status and due date.
- `audit_log` – who accessed or changed which user record or document, and when.
- `event` – analytics events (section 10); no user ID, no free text.
- `event_rollup` – daily aggregates kept after raw events are deleted.

Eligibility rules are data, not code: a small JSON expression language (`all`, `any`, comparisons on profile fields) evaluated by one function.
Each rule carries the citation it came from.

## 6. Ingestion: local database refreshed every 4 hours

> Current setting: the watcher (`make watch`, started by `run.sh`) wakes every `INGEST_EVERY` (24h in `infra/dev.env`). DGFT notifications are checked daily, the other DGFT lists at most once in two days (`interval_minutes` in `data/seed/sources.yaml`). The 4-hour figures below are the original plan.

```
scheduler (every 4 h)
  → for each due source: conditional fetch (ETag / If-Modified-Since)
  → hash vs last snapshot; unchanged → stop
  → store snapshot → parse (HTML table, or Doc AI Parse for PDF)
  → classify: which scheme(s) does this touch?
  → LLM structured extraction into the scheme schema, with citations
  → diff against current version
  → dates/rates/status changes with a clear source → auto-publish, flagged "auto"
    anything else → review queue (approved by the founder in the admin page)
  → on publish: re-embed changed chunks, re-translate, export catalogue JSON to the CDN, trigger a site rebuild
```

Design points:

- **Change detection is cheap, extraction is not.** Every 4 hours we only fetch list pages and compare hashes; Sarvam is called only when something changed.
- **Per-source cadence.** DGFT lists and PIB every 4 hours; EU text and TARIC daily or monthly. The scheduler tick is 4 hours; each source declares its own interval.
- **Seed plus watch.** v0.1 scheme records are curated by hand from the sources in RESOURCES.md (about 20 schemes). Crawlers keep them current; they do not invent schemes.
- **Nothing reaches users unreviewed except low-risk field changes,** and every record shows "last checked" and its source link.
- **Polite and legal.** Respect robots.txt, identify the crawler, rate-limit per host. Do not scrape Indian Trade Portal (explicitly disallowed) or Access2Markets search; link out instead.
- **Failure is visible.** A source failing three runs raises an alert; stale records show an "unverified since" badge rather than silently ageing.

v0.1 adapters, in build order:

1. DGFT notifications, public notices, trade notices, circulars (four HTML tables, PDF links).
2. DGFT EPM hub and guideline PDFs.
3. PIB RSS, filtered to Commerce and MSME.
4. Agreement texts – EU FTA, India–EFTA TEPA, India–UK CETA: one-off load of tariff schedules and origin rules, then watch for amendments and, for the EU, entry-into-force news.
5. DGFT ITC(HS) and RoDTEP Appendix 4R PDFs – one-off table extraction, then watch.
6. TARIC monthly Excel – current EU duty by code.
7. CBIC drawback notifications (reachability to be confirmed).

## 7. Matching

1. **Product to HS code.** Embed the product description, retrieve the nearest ITC(HS) entries, let the LLM choose the top three, and ask the user to confirm. Everything downstream depends on this.
2. **Hard filter.** Evaluate each scheme's eligibility rules against the profile. Result per scheme: eligible, eligible if (missing items listed), not eligible (reason).
3. **Rank.** By estimated rupee value where computable (RoDTEP rate × export value, TRACE reimbursement), then by effort and deadline.
4. **Explain.** The LLM writes the "why this fits you" text only from the scheme record and rule results, with citations. It does not decide eligibility.
5. **Disclose.** Every result carries "indicative, confirm with the issuing authority" and the verification date.

## 8. Apply layer: guided filing

The app never logs in to a government portal. It makes the user's own filing fast and hard to get wrong.

**Filing sheet.** For each application (IEC, RCMC, a TRACE claim, a certificate of origin…):

- The portal's fields in the order they appear, grouped by portal page.
- For each field: the exact value to enter with a copy button, where the value came from, and a one-line note in the user's language on what the portal is asking.
- Documents to attach at each step, with format and size limits.
- Where to click next, fees, and how long approval usually takes.
- A "done / stuck" control per step; "stuck" opens the assistant with that step as context.

**Two ways to fill it.**

| Path | What happens |
|---|---|
| Upload documents | The user uploads IEC, Udyam, GST, PAN, bank letter once. Doc AI Extract reads the fields; the user confirms any low-confidence value; every filing sheet is filled with exact values |
| No upload | The app lists the documents to keep at hand and shows each field with instructions on where to find the value on the document |

Form templates are part of the catalogue: curated by hand for the v0.1 forms and versioned, since portals change.

Later options, not in the first release: filing certificates of origin and eBRC through DGFT's official APIs with the exporter's credentials; pulling documents from DigiLocker.

**Stay on our site until the last step.** A scheme page must answer everything short of typing into the government form:

- *Reference lists inside the site.* Where eligibility depends on an official list, the list is loaded into our catalogue and searchable on its own page. Built for RoDTEP Appendix 4R: 10,642 product codes with rate and cap, searchable by code or product name. The list page states its in-force date and links any later official changes not yet merged.
- *Step-by-step guides.* Each scheme can carry a guide: what you need first, documents to keep ready, numbered steps, the form's field labels in order with what to enter, what we could not confirm, and the official helpdesk.
- Official PDFs are linked only as the source, never as the place to find the answer.

Known gaps: the 4R list is the 10 Oct 2024 schedule without the May 2025 and May 2026 code changes merged; product-name search only sees the schedule's own terse descriptions, so many lines read "Other" until the full ITC(HS) descriptions are joined in.

## 9. Data protection (India and EU)

Target: India's Digital Personal Data Protection Act 2023 with its 2025 Rules, and the EU GDPR.
GDPR may not strictly apply to Indian users in India, but building to it costs little now and covers EU-based users and contacts later.
The legal points below are from general knowledge, not re-checked this session; have a lawyer confirm them before launch.

**What we collect, and what we refuse to collect**

| Data | Purpose | Kept for |
|---|---|---|
| Phone number | Sign-in | Life of the account |
| Business profile (products, state, size, registrations) | Matching and filing sheets | Life of the account |
| Uploaded documents | Reading field values | Raw file deleted 30 days after upload by default, or at once on request; extracted fields kept with the profile |
| Voice clips | Transcription | Not stored; discarded once transcribed |
| Assistant conversations | Answering follow-ups | 90 days |
| Analytics events | Finding friction | 90 days raw, then aggregates only; never linked to an account |

Not collected: Aadhaar numbers (masked out if present on an uploaded document), precise location, contacts, anything about children. The service is for adults running a business.

**Built into the product**

- **Consent before collection.** A short notice in the user's own language (translated through Sarvam, reviewed for the main languages) listing each purpose separately. Document upload and analytics are separate, optional consents. Every consent and withdrawal is recorded with the notice version shown.
- **Rights, self-service.** In settings: see my data, download it, correct it, delete my account, withdraw a consent, raise a grievance. Each creates a tracked request with a deadline (30 days, the GDPR limit).
- **Erasure that is real.** Deleting removes database rows and stored files, and requests deletion at Sarvam where it holds a copy. Backups expire within 35 days.
- **Minimisation by default.** Each feature works with the least data: matching works without any uploads.
- **Security.** Encryption in transit and at rest; identifiers such as PAN additionally encrypted per field; private bucket with short-lived signed links; every access to a user document written to the audit log; access by role.
- **Residency.** Database, storage and backups in an Indian region. No user data leaves India except where a user in the EU is served, which needs its own transfer terms.
- **Processors.** Sarvam and the hosting provider process user data on our behalf: sign a data processing agreement with each, and confirm Sarvam's retention (Doc AI keeps files 8 days) and that inputs are not used for training.
- **Breach plan.** A written runbook: notify affected users and the regulator promptly, with a detailed report within 72 hours.
- **Records.** A register of what is processed and why, and a short impact assessment for the document vault.
- **Logs.** Access logs kept one year (a DPDP Rules requirement, to confirm), without document contents.

**To settle with a lawyer:** whether GDPR applies at launch; DPDP Rules phase-in dates (most duties are understood to apply from about May 2027); the grievance officer and, if required, an EU representative; exact log-retention duty.

## 10. Usage analytics

Goal: see where people drop off, hesitate or get stuck, at near-zero page cost and without tracking individuals.

**Approach: first-party, no third-party script.** A tracker of about 1 KB in the app bundle queues events and sends them in batches with `navigator.sendBeacon` to `POST /e` on our own `api`.
There is nothing heavy to move off the main thread, so Partytown is not needed for this.
Partytown is worth adding only if a third-party tool (Google Tag Manager, a session-replay product) is brought in later; it would then keep that script in a web worker. It is still labelled beta and third-party tools would also weaken the privacy position in section 9.

**What an event contains:** event name, screen, step, timestamp, duration, interface language, device class, connection type, app version, and a random session ID held in memory only.
**What it never contains:** user ID, phone, IP address (dropped at intake), typed or spoken text, document contents.

**Events that reveal friction**

| Signal | Events |
|---|---|
| Funnel drop-off | `intake_started`, `profile_confirmed`, `results_viewed`, `checklist_opened`, `sheet_opened`, `sheet_completed` |
| Voice trouble | `voice_started`, `voice_failed`, `voice_retried`, `switched_to_typing` |
| Our mistakes | `profile_field_corrected` (which field), `hs_code_changed` |
| Filing trouble | `field_copied`, `step_done`, `step_stuck` (which form and step), time per step |
| Assistant | `question_asked` (topic label only), `answer_rated` |
| Speed as users feel it | page load timings, time to first streamed word |

Server-side, `api` also records Sarvam latency and error rates per endpoint and language, at no cost to the page.

**Storage and reading.** Events go to a Postgres table partitioned by day; a nightly job writes aggregates and drops raw events after 90 days. The admin page shows the funnel, drop-off by language and step, the most-stuck form steps and the most-corrected profile fields.
If volume outgrows Postgres, the intake endpoint can write to a columnar store without changing the client.

**Consent.** Analytics is listed in the consent notice with an opt-out; with no cookies, no stored identifier and no account link, it is designed to sit at the low-risk end of both laws (to confirm with the lawyer).

## 11. Instant page load

Budget, enforced in CI with Lighthouse on a throttled mid-range Android profile: main content visible in under 1.5 s on 4G, under 100 KB of compressed JavaScript on first load, no layout shift.

- **Pre-built HTML on a CDN.** Every page, including each scheme page in each language, is static HTML. First paint needs no API call.
- **Catalogue from the CDN, not the API.** On publish, `ingest` exports versioned JSON per language to the public bucket. Browsing schemes never touches the database.
- **API only for what is personal:** voice, profile, matching, filing sheets, assistant. Those screens render their layout at once and stream content in.
- **No third-party scripts at all.** No tag manager, no external fonts, no chat widget.
- **System fonts for Indian scripts.** Phones already ship good fonts for them; downloading web fonts for 13 scripts would be the single largest cost on the page.
- **Small interactive pieces.** Static content ships as HTML; JavaScript loads only for the recorder, forms and assistant, split per screen.
- **Service worker.** Caches the app shell and the user's language catalogue, so repeat visits open immediately and the checklist works offline.
- **Stream every model reply** over SSE so text appears at once; run independent Sarvam calls in parallel.
- **Same region.** API and database in one Indian region; brotli and HTTP/3 from the CDN.

**Measured, 27 Dec 2026.** The landing page loads 138 KB of compressed JavaScript, over the 100 KB budget. About 129 KB of that is React and the Next.js runtime; our own code is about 2 KB.
The page content itself is pre-built HTML (4 KB), so what the user sees does not wait for that JavaScript. Time to visible content on a throttled phone has not been measured yet.
Getting under 100 KB needs a framework that ships no runtime on static pages (for example Astro), not tuning.

## 12. UX principles

- One question per screen, large touch targets, voice button always present.
- Plain words first, official term second ("Export licence number (IEC)").
- Progress is always visible: "3 of 7 steps to be EU-ready".
- Money and deadlines up front; legal detail one tap away.
- Never a dead end: every "not eligible" says what would change it.
- Works on a low-end Android phone on a slow connection.

## 13. Repository layout

```
web/                 Next.js app (static export)
server/
  cmd/api/           public API service
  cmd/ingest/        scheduled ingestion service
  cmd/migrate/       database migrations
  internal/{sarvam,intake,catalog,ingest,match,apply,assistant,privacy,events}/
  internal/platform/ config, db, auth, logging
  db/migrations/     goose
  db/queries/        sqlc
data/seed/           curated scheme, compliance and form-template YAML, with sources
data/fixtures/       saved source pages for adapter tests
infra/               docker-compose.yml, Dockerfiles
docs/                this plan, resources, decisions
```

## 14. Milestones

| # | Deliverable | Done when |
|---|---|---|
| M0 | Skeleton: both services, DB roles and migrations, Sarvam client, CI with the page-speed budget, consent and event plumbing | One STT and one chat call succeed; an event reaches the database; the empty site meets the budget |
| M1 | Catalog: schema, seed of ~20 schemes and ~20 compliance items, admin review page | Seed loads; each record has sources and a verified date |
| M2 | Intake: voice and text to confirmed profile, HS code suggestion | A spoken Hindi and Tamil description yields a correct profile |
| M3 | Matching and results, tariff view for EU, UK and EFTA, translated output | Three test businesses (garments, spices, auto parts) get sensible, cited results |
| M4 | Ingestion: DGFT and PIB adapters, 4-hourly schedule, diff and review queue | A replayed DGFT change produces a review item and an updated record |
| M5 | Readiness checklist, document vault, filing sheets, Q&A | A user completes an IEC and a TRACE filing sheet end to end, with and without uploads |
| M6 | Hardening: auth, privacy self-service screens, analytics dashboard, observability, evals, load and cost checks | Section 15 list closed |

M0–M3 make a demo; M4–M5 make the MVP.

## 15. Production readiness built in from the start

- **Config and secrets** from environment only; separate dev, staging, prod.
- **Auth:** phone OTP; profiles usable anonymously first, claimed on sign-in.
- **Privacy and analytics:** sections 9 and 10; consent and event plumbing go in at M0, not at the end.
- **Provider isolation:** only the `sarvam` package knows the vendor, so models can be swapped.
- **Cost and limits:** per-request cost logging; pay-as-you-go limits are 60 requests/min for chat and translate, so queue and cache.
- **Quality:** a fixed evaluation set (profiles with expected schemes, voice clips per language) run in CI on prompt or model changes.
- **Observability:** structured logs, request tracing, ingest-run dashboard, stale-data alerts.
- **Content safety:** disclaimers, citations, human review of catalog changes, versioned records so any answer can be traced to the text it used.

### Hosting

Local for now (Docker Compose). Free options to move to later, from general knowledge and not re-checked today; free tiers change, so confirm limits before relying on one:

| Part | Option | Note |
|---|---|---|
| Website | Cloudflare Pages | Free static hosting on a CDN |
| Everything else on one machine | Oracle Cloud Always Free VM, Mumbai or Hyderabad | Runs api, Postgres and the 4-hourly job under Docker Compose; keeps all data in India. Preferred |
| API, serverless | Google Cloud Run, Mumbai | Free monthly allowance; scales to zero. Cloud Scheduler can trigger the ingest job |
| Database, managed | Supabase (Mumbai) or Neon | Free Postgres with pgvector; free projects pause when idle |
| Ingest schedule | GitHub Actions scheduled workflow | Free minutes; start times can be delayed |

Check the region of any managed option against the data-residency rule in section 9 before storing user data there.

## 16. Risks and open questions

| Risk | Mitigation |
|---|---|
| EU deal not in force, so its benefit is in the future | Lead with schemes claimable now and the UK and EFTA deals, which are live; show the EU as "get ready" |
| Portal forms change and filing sheets go stale | Form templates versioned with a verified date; "stuck" reports flag a template for re-check |
| Wrong eligibility advice | Rules as data with citations, human review, "indicative" labelling |
| Tariff schedules are PDF only | One-off extraction with spot checks; show the source page for every rate |
| Sources block or change layout | Adapter tests on saved fixtures, alerts, link-out fallback |
| Translation quality for official terms | Glossary of fixed terms kept in English plus local gloss; native review for the top languages |
| 12 of 23 languages lack TTS and native LLM support | Text-only replies through translation for those languages |
| HS code misclassification | User confirmation step; show top three with plain descriptions |

Decided:

- Scope covers the EU, EFTA and UK deals.
- Filing is guided (filing sheets); no filing on the user's behalf in the first release.
- Backend is Go; frontend is a static Next.js export.
- Ingestion is its own scheduled service, separate from the API.
- The founder approves catalogue changes in the admin page.
- Analytics is first-party and cookieless; no third-party scripts.

Still open:

- A lawyer's check of section 9 before real users' documents are stored.
- Hosting: local for now; free options are listed in section 15.
- Whether to keep Next.js at 138 KB of JavaScript or move the site to a lighter framework (section 11).
