# Search evals (template)

`search-cases.yaml` holds messages with the answer a trade expert would accept. Nothing runs these yet; this folder fixes the format so cases can be collected now.

## How a run is meant to work

1. Send each case to `POST /v1/intake` three times (follow-up turns go in `history`, as the page sends them).
2. Score each run:
   - **product**: pass if any returned own-product line is in `own_codes`; partial if only in `also_ok`; fail if any is in `never_codes` or none match.
   - **schemes**: pass if every `schemes_must` is present and no `schemes_never` is.
   - **facts**: `is_business`, `sells`, `journey`, `state`, `question` each match.
3. Report, per case, how many of the three runs passed and whether the three runs agreed with each other. A case that passes two runs out of three is a stability failure, reported separately from a wrong answer.

## Before the numbers mean anything

- Every example in the file is marked `reviewed: false`. A reviewer with tariff classification experience needs to confirm or correct the expected codes.
- Aim for about 50 cases: each supported language at least twice, mixed-language messages, voice recordings, look-alike traps (coconut and cocoa), services businesses, and messages that are not about a business.
