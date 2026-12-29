# Internal task board

Work that is known but not being done now. Newest at the top of each list. Not shown on the website.

## Waiting on someone outside the team

- **Official IEC lookup through API Setu.** DGFT's "Importer-Exporter Details API" (`GET https://apisetu.gov.in/dgft/v1/iec/{iec}`) would let a visitor check an IEC by typing the number only, with no picture code. Access is given to organisations, not individuals: it needs an API Setu partner account (https://partners.apisetu.gov.in/signin), approval for the DGFT API, and a key plus client id. The API was not listed in the public directory on 28 Dec 2026, though its address still answered "key missing".
  - Our side is built: put `APISETU_API_KEY` and `APISETU_CLIENT_ID` in `.env` and `server/internal/iec` switches from DGFT's public form to the API.
  - To confirm on the first real answer: the meaning of `iecStatus` codes (0 is assumed to mean active).

## To check with real data

- **"Check your IEC" result reader.** The reader for DGFT's public result page was written from the field labels in the IEC help file, without a real result page. Try it with a real IEC; if the card falls back to the DGFT link, set `IEC_SAVE_RAW=<file>` for one run to capture the page and fix `Read` in `server/internal/iec/iec.go`.
- **Search with live language-service calls.** The new shortlist, trade-name list and picking prompt have only been tested without the service. Needs credits.

## Later

- "Which products gain most from the EU deal": add the GSP rate India pays today (the page shows the EU's normal rate, so the saving is overstated where a GSP rate still applies); add the product-specific origin rules (Annex 3-B is a PDF); load the UK schedule the same way (rates are open through the UK Trade Tariff API).

- Translate the scheme, guide and deal text into the nine languages still shown in English (about 199,000 characters each), and the newer card wording in all eleven.
- Embed the 54 products that changed in the last RoDTEP reload (about 12,000 characters, paid).
- Human review of `data/seed/aliases.yaml` (408 trade names, all marked unreviewed).
- Admin approval step before a changed scheme is published; an admin screen for settings.
- Privacy notice page and a retention period for usage events.
- Page weight is over the 100 KB budget (`bun run budget`).
- Search: look up by tariff heading first; cap results per heading.
- Document `app.setting` in `docs/SCHEMA.md`.
- RoSCTL rate tables; lawyer review of scheme wording; hosting.
