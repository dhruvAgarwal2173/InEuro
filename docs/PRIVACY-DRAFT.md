# Privacy notice: draft

**Status: a draft for the owner and a lawyer to check. Not legal advice.**
It describes what the code does as of migration 0017. If the code changes, change this.

Part 1 is now the website's privacy page, `/{lang}/privacy/`, and Part 2 its first-visit notice. The words visitors see are in `web/dictionaries/en.ts` (`privacy`, `notice`); they follow this file, in shorter rows, and nothing there has been checked by a lawyer yet. They go public when the site is deployed.
`[square brackets]` are blanks. On the page they are filled like this: the contact address is `CONTACT_EMAIL`, given when the site is built; complaints go to the same address; 90 days is the `visitor_retention_days` setting; 7 days to delete is this draft's figure; the hosting row is left out while the database is on the owner's computer.

## Part 1. Wording for the privacy page

### What this site keeps about you

InEuro has no accounts. We never ask for your name, phone number or email, and we do not keep what you type or say: your words are sent to be answered and are not stored. A GST number or PAN typed into the business type box is read on your device and is not sent anywhere. The exceptions are the three official lookups: your export number (IEC) and firm name, a drug licence number or a Udyam number. If you use one, what you type is sent to that official website to be looked up, and we do not keep it.

We do keep a small record of each browser that uses the site:

| What | Example | Where it comes from |
|---|---|---|
| A random visitor number, held in one cookie called `ineuro_vid` | `Ab3xK…` | We make it. It says nothing about you. Page scripts cannot read it |
| Your network (IP) address | `203.0.113.7` | Your connection |
| Your device, as your browser describes it | "Android phone, Chrome", and the browser's full identification line | Your browser sends this to every site |
| Your browser's language setting | `hi-IN, en` | Your browser |
| Roughly where your connection is, and your internet provider | India, Maharashtra, Pune; Reliance Jio | Worked out from the address by Cloudflare, our network provider |
| Screen and window size, device memory, connection type, time zone | 412 × 915, 4 GB, 4g, Asia/Kolkata | Your browser, when you allow analytics |
| When we first and last saw this browser | | |
| Which pages you opened and which buttons you pressed | "opened the RoDTEP page", never what you typed | The site |
| How much of the allowance for voice and sentence search you have used | "voice, ₹0.12, 29 Dec" | Counted by us. Never the words or the recording |

We do not build a fingerprint of your device beyond this list, and we do not combine this with data from anywhere else.

### Why we keep it

1. **To keep voice and sentence search from being overused.** Each use of voice input or sentence search costs us money. (The API can also translate and read aloud; the website does not use those today.) Each browser, each network address and the whole site have a limit. The cookie and the address are how we count. Without them we could not offer these features at all.
2. **To understand how the site is used**, so we can fix what confuses people: which pages are opened, on what kind of device and connection, in which language, from which part of the country.

We do not use it for advertising, we do not sell it, and we do not give it to anyone else.

### Who else handles it

| Who | What they handle | Why |
|---|---|---|
| Cloudflare | Every request, including your address | Delivers the site and protects it |
| Sarvam AI | The sentences you send and the recordings you make with voice input. In the product search on a trade deal's page, a product name that our own list cannot match is sent as well. Not your address, cookie or device | Turns speech into text, understands the sentence, matches product names |
| DGFT | Your IEC and firm name, only when you use the export number (IEC) check | Its website looks them up |
| The national drugs licensing portal (statedrugs.gov.in) | A drug licence number, only when you use the licence check | Its website looks it up |
| The Udyam registration site (udyamregistration.gov.in) | Your Udyam number, only when you use the Udyam check | Its website looks it up |
| [Fly.io and Neon, if the site moves off our own computer] | The database, which holds everything listed above. Stored in [Singapore] | Hosting |

### How long

[90] days. The record of your browser is deleted [90] days after your last visit. Your address and visitor number are removed from each page-view and usage record [90] days after it was made. What remains is counts that point to nobody: "a phone in India opened this page", "₹0.12 of voice on this date". The cookie expires [90] days after it is set.

### Your choices

- **Do Not Track / Global Privacy Control.** If your browser sends either signal, we record no page views or device details for you at all. If you use a paid feature we still set the cookie and count your address against the limits, and nothing else.
- **See what we hold.** Open [`/sarvam/ineuro/api/v1/privacy/me`] in the same browser.
- **Have it deleted, or corrected, or ask a question.** Write to [contact email] with the visitor number shown on that page, or the date, time and network address you used. We will delete it within [7] days and confirm.
- **Clear the cookie** in your browser at any time. The site keeps working.
- **Complain.** [Name and contact of the person responsible / grievance officer]. You may also complain to the Data Protection Board of India, or to your data protection authority if you are in the EU.

### Children

The site is for businesses and is not meant for anyone under 18.

## Part 2. The one line shown on first visit

> This site sets one cookie and notes your device type and network address, to keep voice and sentence search from being overused and to see how the site is used. [Details]

If the lawyer says analytics needs agreement first (see below), the line becomes a choice, for example:

> We use one cookie to keep voice and sentence search from being overused. May we also record how you use the site (pages opened, device type, network address) to improve it? [Yes] [No] [Details]

The website would then send `"consent": true` or `false` with its analytics, and the administrator set `analytics_visitor_data` to `2` (store only with a yes). Both already work in the API. The website does not ask today: its notice is the first form above, with an "OK" that only closes it.

## Part 3. What a lawyer should confirm

1. **Consent for analytics.**
   - EU ePrivacy rules: storing or reading a cookie that is not strictly necessary needs prior consent. Using `ineuro_vid` and the address for analytics is probably not "strictly necessary". Today the default (`analytics_visitor_data = 1`) records analytics unless the visitor's browser objects or the page reports a refusal: that is notice and opt-out, not opt-in.
   - India's DPDP Act, 2023: processing needs consent with a notice, or one of the listed "legitimate uses". Analytics is not obviously one of them.
   - If consent is needed: set `analytics_visitor_data` to `2` now (one command, in [DEPLOY.md](DEPLOY.md)) and have the website ask. Until the website asks, `2` means analytics names no visitor at all.
2. **Lawful basis for the budget.** The cookie, the address and the usage ledger on the paid routes are kept to protect the service from overuse. Confirm this is covered as "strictly necessary" for a service the visitor asked for (ePrivacy), as legitimate interest (GDPR Art. 6(1)(f), with a short written balancing test), and under the DPDP Act (which has no general legitimate-interest ground: is a notice plus use of the feature enough, or is consent needed here as well?).
3. **Is 90 days right** for both purposes, or should analytics be shorter than the budget ledger? It is one setting (`visitor_retention_days`).
4. **The raw address and full User-Agent.** The owner asked for both. Would a shortened address (for example the /24 or /64 network) and the parsed device alone do for analytics? The budget needs the full address only on the ledger.
5. **Precise enough to matter?** City and internet provider from the address are kept. Confirm that is acceptable without consent, or drop the city.
6. **Cross-border transfer.** On the laptop the data stays in India. On Neon and Fly.io it would be stored in Singapore, and Cloudflare and Sarvam process data wherever they run. Confirm what the DPDP Act's transfer rules and GDPR Chapter V require (processor agreements, standard contractual clauses).
7. **Processor agreements** with Cloudflare, Sarvam AI, and later Fly.io and Neon. In particular: does Sarvam keep or train on the text and audio it is sent?
8. **Notice in Indian languages.** The DPDP Act expects the notice to be available in English or a language of the Eighth Schedule; the site is offered in eleven languages.
9. **A named contact** (and whether a grievance officer or EU representative is required at this size), and the time allowed to answer a request.
10. **Children.** The DPDP Act treats under-18s specially (verifiable parental consent, no tracking). Is "not meant for anyone under 18" enough for a business site?
11. **Identity for deletion requests.** We delete on the visitor number or address alone. Is that sufficient proof, given that an address can be shared?
12. **The `/v1/privacy/me` page** shows the stored record to whoever holds the cookie. Confirm that is an acceptable way to give access.

## Part 4. What the code does, for whoever checks this

| Promise | Where |
|---|---|
| Only the listed fields are stored | `server/db/migrations/0017_visitor_budget.sql`; [SCHEMA.md](SCHEMA.md), "Visitors and spending" |
| Words and recordings are never stored | `server/internal/budget` (a ledger row has no field for them; a test fails if one is added) |
| Nothing personal is written to logs | `server/internal/visitor` logs counts and error codes only; the Worker's request logging is off (`deploy/worker/wrangler.jsonc`). `wrangler tail` is the exception: it prints every API request with the visitor's address and the full address line (a typed product name included). Use it to find a fault, never into a file that is kept |
| Removed after the retention period | `visitor.Service.Purge`, run by the API one minute after start and every six hours. **Only while the API runs:** a laptop that is switched off removes nothing until the API is next started, so start it (or empty the `usage` schema and `analytics.event`) once the demo is over |
| Words typed are not kept | Not in the database and not in a log. One thing holds them in memory only: a product phrase sent for meaning-search is remembered with its vector until the API restarts, so the same phrase is not paid for twice (`intake.EmbedPhrase`, at most 5,000 phrases). An IEC and firm name are passed on to DGFT and forgotten (`internal/iec`) |
| Do Not Track / Global Privacy Control | `/e` stores nothing; paid routes store the cookie id and address only (`visitor.MayDescribe`) |
| Export and delete | `GET /admin/visitors/export`, `DELETE /admin/visitors`, by visitor number or address ([DEPLOY.md](DEPLOY.md)) |
| Not in backups of the catalogue | the `usage` schema and `analytics.event` are outside `infra/snapshot.sh` |
| The cookie cannot be forged or read by scripts | HMAC-signed with `VISITOR_SECRET`; `HttpOnly`, `Secure`, `SameSite=Lax`, limited to `/sarvam/ineuro` |
| Coordinates and postal code are never requested | the Worker forwards country, region, city and network only (`deploy/worker/src/routing.js`) |
