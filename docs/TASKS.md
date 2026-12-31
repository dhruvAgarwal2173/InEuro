# Internal task board

Work that is known but not being done now. Newest at the top of each list. Not shown on the website.

## Waiting on someone outside the team

- **Official IEC lookup through API Setu.** DGFT's "Importer-Exporter Details API" (`GET https://apisetu.gov.in/dgft/v1/iec/{iec}`) would let a visitor check an IEC by typing the number only, with no picture code. Access is given to organisations, not individuals: it needs an API Setu partner account (https://partners.apisetu.gov.in/signin), approval for the DGFT API, and a key plus client id. The API was not listed in the public directory on 28 Dec 2026, though its address still answered "key missing".
  - Our side is built: put `APISETU_API_KEY` and `APISETU_CLIENT_ID` in `.env` and `server/internal/iec` switches from DGFT's public form to the API.
  - To confirm on the first real answer: the meaning of `iecStatus` codes (0 is assumed to mean active).

## To check with real data

- **"Check your IEC" result reader.** The reader for DGFT's public result page was written from the field labels in the IEC help file, without a real result page. Try it with a real IEC; if the card falls back to the DGFT link, set `IEC_SAVE_RAW=<file>` for one run to capture the page and fix `Read` in `server/internal/iec/iec.go`.
- **Search with live language-service calls.** The new shortlist, trade-name list and picking prompt have only been tested without the service. Needs credits.

## Parked: keeping translations cheap as the content changes

Researched on 31 Dec 2026 and set aside. The work is to be done on the branch `feature/cheap-translations`, where this list is broken into tasks; nothing is built yet. Prices were read from each provider's pricing page that day; check them again before acting.

What a full run costs (scheme and guide text, about 200,000 English characters, into nine languages): Claude Haiku 5.5 in batch mode about $0.50 to $1; Claude Sonnet 5.6 in batch mode about $9; AWS Translate about $27; Google Translate $26 to $37; Sarvam Translate about Rs 3,600. The Claude figures assume a token count for Indian scripts that was not measured; the high case is about double. So the bill is not the constraint: quality in Odia, Assamese and Punjabi, and the effort of reviewing changes, are.

To do, cheapest first:

- [ ] **Tidy text before fingerprinting it, and split by sentence** (`server/internal/ingest/translate.go`, `web/scripts/translate-ui.ts`). Spacing, Unicode form and punctuation edits then resend nothing; one changed sentence resends one sentence, with its neighbours passed as context only. No cost.
- [ ] **Take rates, dates, amounts and notice numbers out of the prose** as placeholders, and key the translation on the templated English. A rate change then needs no translation. No cost; template work per piece, and some languages need care with word agreement and number format.
- [ ] **Check every translation mechanically**: every number, date and placeholder in the English must be in the translation. No cost; catches wrong facts, not wrong meaning.
- [ ] **Send bulk and changed text to Claude Haiku in batch mode**, with the glossary in a cached system prompt (keep each request under 100,000 tokens; the glossary must be long enough to cache). Results come back within a day. Needs an Anthropic API key in `.env`; the project has none today.
- [ ] **A stronger model only where it pays**: Sonnet in batch mode for Odia, Assamese and Punjabi and for eligibility and rate text. First measure whether Haiku is already good enough.
- [ ] **Use traffic to choose which languages get a human spot check**, not which get translated. Translating a page only when first asked for saves cents and makes the first view slow.
- [ ] **IndicTrans2 (MIT licence) on our own machine as a second opinion** for Odia and Assamese. No per-call cost; needs hosting. Sarvam's open translate weights are GPL-3.0.

Before any of this goes live: a native reader checks a sample in Odia, Assamese and Punjabi. They score lowest in published benchmarks on every system, and no published evaluation of the current Claude models exists for them.

Sources: https://platform.claude.com/docs/en/about-claude/pricing, https://www.sarvam.ai/api-pricing, https://cloud.google.com/translate/pricing, https://aws.amazon.com/translate/pricing/, https://github.com/AI4Bharat/IndicTrans2, https://arxiv.org/pdf/2305.16307, https://arxiv.org/abs/2301.13294.

## Later

- "Which products gain most from the EU deal": add the GSP rate India pays today (the page shows the EU's normal rate, so the saving is overstated where a GSP rate still applies); add the product-specific origin rules (Annex 3-B is a PDF); load the UK schedule the same way (rates are open through the UK Trade Tariff API).

- Translate the scheme, guide and deal text into the nine languages still shown in English (about 199,000 characters each), and the plan steps and licence rows in all eleven. The site's fixed text is done in all eleven (31 Dec 2026). How to do it cheaply: the parked section above.
- Embed the 54 products that changed in the last RoDTEP reload (about 12,000 characters, paid).
- Human review of `data/seed/aliases.yaml` (408 trade names, all marked unreviewed).
- Admin approval step before a changed scheme is published; an admin screen for settings.
- Privacy notice page and a retention period for usage events.
- Page weight is over the 100 KB budget (`bun run budget`).
- Search: look up by tariff heading first; cap results per heading.
- Document `app.setting` in `docs/SCHEMA.md`.
- RoSCTL rate tables; lawyer review of scheme wording; hosting.
