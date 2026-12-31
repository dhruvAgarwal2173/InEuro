# Flow contract: intake, profile and plan (slice 1)

This is the one contract for slice 1. Two engineers build against it in parallel: SERVER (Go) and WEB (Next.js).
If code and this file disagree, the file is right until the tech lead changes it. Do not edit it yourself; report the mismatch.

Written 29 Dec 2026. Figures were read from the local Postgres (migration 15) on that day.

Revised 29 Dec 2026, second pass, after the owner used the first build. Three things changed, and nothing on the server:

- **Already answered: do not ask.** A fact the person gave is shown, not asked again. Only open questions are drawn, one at a time (2.10, decision 16).
- **A conversation by voice, only when the person starts with the microphone.** The home page stays typing-first. The microphone gets its own states (2.1), and a spoken follow-up is read in code, with no model call (2.11).
- **Moving between screens without a page load** (2.13).

The state question is now a search box (2.12). Rows 1 to 35 keep their numbers; rows 36 to 63 are new.

Contents

1. What is built
2. The state machine
3. TypeScript types
4. Server API
5. Actions catalogue
6. Insight facts, sentences and caveats
7. Catalogue files written by the ingest
8. Who owns which files
9. Acceptance checks
10. Decisions taken in this file

---

## 1. What is built

**Home (`/{lang}/`)**

- The heading is the question: "What do you make or sell?"
- One text box. As the person types, product matches appear under it. Tapping a match costs no paid call.
- The same box takes a sentence (Send) or speech (the mic button beside it). That is one `POST /v1/intake` turn.
- One chip: "I don't have a business yet". It sits above the matches, so the list never moves it.
- After a product is known, the page shows **what was understood** (product, and the state and the export answer once known), each with "Change", and then **one open question at a time**: the state, then whether they already export. A fact that is already known is never asked.
- The state is picked from a search box that filters all 36 states and union territories as the person types (2.12).
- A question appears first if the product is unclear: "Which is closest to your towels?"
- Answers to the questions never call `/v1/intake`.
- **If one sentence gives all three facts** and no plan is saved on the device, the plan opens with no further tap. Its strip says "This is what we understood" with "Change" (decision 16).
- **If the person started with the microphone**, the questions that follow are a short conversation: the question is shown, the microphone opens by itself for one short answer, and the answer is read in code (2.11). The choices to tap stay on screen the whole time. A person who types is never listened to and nothing is spoken.
- A returning visitor sees "Your plan: 2 of 3 steps done" with a Continue button.
- The other home sections stay as they are, below the intake.

**Plan (`/{lang}/plan/`)**

One reading column:

1. Strip: "Cotton T-shirts · Tamil Nadu · Not exporting yet · Change".
2. One insight: a headline with two numbers, one sentence on the duty, a caption with year and source.
3. "The catch".
4. One line, only when something limits the export of a product or a notice about it has not been read: "The export rule for your goods: Needs an export licence" (one line for each such product when there are several), with "See what to do", which opens "Prepare your product". Nothing when every position is free. The rule itself is the first thing in "Prepare your product": for each product a card with the label of its position, the facts that survive reconciliation (the one that decides first, a fact about some kinds named with "Only for: …"), "What to do:" with the conditions a fact sets, and in small print "Check the official source:" with a link to the notice and where in it to look. A product whose position is Restricted also gets the tickable step "Export authorisation for restricted goods". A notice nobody has read is listed by title, the only place the reader is asked to read one.
5. "Get ready to export": one list with one count and one meter. Its parts, in order, each shown only when it has something: "Prepare your business", "Prepare your product", "Prepare for Europe", "Prepare each shipment", "Claim your refunds" (`web/lib/readiness.ts` says which part a step or a licence belongs to). A line is a step of the catalogue or a licence the product needs; both have the same tick box. The first line not ticked is marked "Do this next" and carries the page's main button. A scheme's helpdesk sits on the step of that scheme. "Prepare your business" also holds the business type box, the IEC check and the Udyam check.
6. "More": other products, schemes that fit (a helpdesk with no step of its own sits under its scheme's card), "Show the working".
7. Footer: "Checked on <date>" and the deal status.

The page reads the saved profile, or `?code=&stage=&state=` so the address can be shared. "Share my plan" gives that address with the ticked steps added (`&done=`), so the plan and the progress travel together (2.7).

**No business yet:** chip, then state (or skip), then a holding screen on `/plan` with one link to the existing gains list. No idea cards in slice 1.

**Header:** a plan bar under the header on every page except home and `/plan`, when a plan is saved. Nothing is removed from the header.

**Paid calls**

One intake turn is three or four requests to the language service (a translation, the reading of the facts, one embedding, the pick of the product line). One transcription is one request. Rupee figures are estimates from the price note in `docs/RESOURCES.md`; nothing here was measured, because no paid call was made while building this.

| Path | Calls to our paid routes | About |
|---|---|---|
| Type, pick a match, tap the answers | none | ₹0 |
| Type a sentence, Send, then taps (or none, when it gave all three facts) | 1 intake | ₹0.2–0.4 |
| Speak a sentence that gives all three facts | 1 voice, 1 intake | ₹0.3–0.5 |
| Speak the product, then tap the answers | 1 voice, 1 intake | ₹0.3–0.5 |
| Speak the product, then speak both answers | 3 voice, 1 intake | ₹0.35–0.55 |
| Nobody spoke | none: an empty recording is never sent | ₹0 |
| A spoken answer the code could not read | the transcription already made | about ₹0.03 |
| No business chip | none | ₹0 |
| Opening `/plan`, or getting it ready in the background | none (`/v1/plan` reads the database only) | ₹0 |

The text-to-speech and translate routes are never called by this flow. The most the page can spend without a tap is two short transcriptions (the state, then the export answer), at most 10 seconds each.

---

## 2. The state machine

The whole flow runs on one pure machine in `web/lib/flow.ts`.
It has no React, no storage, no network and no clock. Dates come in on events.
Components only render `flow.at` and `flow.ctx`, and send events. They hold no flow rules.

Three things stay outside the machine because they are widgets or bytes, not flow:

- the text in the product box and the list of matches under it (`ProductPicker`), and the text in the state box (`StatePicker`);
- the recording itself: the open microphone, the audio and the seconds counter live in `lib/recorder.ts` and the hook. The machine knows only which microphone state it is in;
- the full plan answer from the server (the machine keeps only its date, its action ids and product names).

The microphone phases are machine states since the second pass. They used to be hidden inside `ProductPicker`.

### 2.1 States

| State | Page | Meaning | Screen |
|---|---|---|---|
| `boot` | both | Before the saved profile is read. This is the static page, and it is all a first visit paints before the script runs. A move inside the site never paints it (2.13). | Heading and a box that waits, or the plan's title and its skeleton |
| `start` | home | Nothing chosen yet. | Question, box, chip, matches. A "Your plan" banner if a plan is saved |
| `sending` | home | One `/v1/intake` request is running. | Box disabled, "Looking up your product…" |
| `asking` | home | The product is known, or there is no business. | "This is what we understood" with "Change" beside each fact, then the one open question. "Show my plan" when nothing is open |
| `listening` | home | The microphone is open for one answer. | The screen under it, with "Listening…", the seconds, "Stop and send" and "Cancel". The choices stay visible |
| `transcribing` | home | One `/v1/intake/voice` request is running. | The same, with "Writing down what you said…" and "Cancel" |
| `unheard` | home | The microphone closed with nothing usable: nobody spoke, the words did not answer the question, or the speech service failed (`problem` says which). | The screen under it, the message, the mic button, the choices |
| `mic_off` | home | There is no microphone to use: permission refused, no device, or no recorder in the browser. | The screen under it and the message. Nothing more is listened for |
| `to_plan` | home | Answers are complete. The page moves to `/plan`. | The screen it came from, held still, with "Opening your plan…" only if the move takes longer than a quarter of a second |
| `plan_empty` | plan | There is nothing to show. | "Tell us what you make or sell first" and a link to home |
| `plan_loading` | plan | `POST /v1/plan` is running. | Title, strip, and a skeleton that appears only after a quarter of a second |
| `plan_ready` | plan | The plan is shown. | All seven parts |
| `plan_error` | plan | The plan could not be loaded. | Strip, message, "Try again", and the saved steps if there are any |
| `plan_hold` | plan | No business yet. | Holding screen with one link |

`to_plan` and `plan_empty` have no way out. A new page starts again at `boot`.

**The four microphone states sit on top of `start` or `asking`.** The state under them is `asking` when the draft has a product, a pending choice or "no business" (guard `answering`), otherwise `start`. One rule in `transition()` makes the choices work while the microphone is open:

> In `listening`, `transcribing`, `unheard` and `mic_off`, an event sent by the person that has no row there is handled as `CLOSE` followed by the event itself. If the state under has no row for it either, nothing changes and the same object is returned. Events the hook sends (`INIT`, `INTAKE_*`, `PLAN_*`, `CLIP`, `QUIET`, `MIC_OFF`, `HEARD`, `VOICE_FAIL`, `CLOSE`) are never passed down, and neither is `MIC` from `listening` or `transcribing`.

So a tap on a state, on "Yes", on "Change" or on a product match closes the microphone and counts as that tap, with no extra rows. A transcript that arrives after such a tap finds no row and changes nothing.

A Figma prototype has one frame per row of this table, named by the state id.

### 2.2 Events

| Event | Sent when | Carries |
|---|---|---|
| `INIT` | The page has mounted and read the profile. Sent before the first paint (2.13) | `page`, `lang`, `saved`, `query`, `on` (today, `YYYY-MM-DD`: the day given to ticks taken from a link), `unchecked?` (true when the plan was opened straight from a sentence or from a spoken last answer, rows 37, 47 and 50) |
| `PICK` | A match under the box is tapped | `product` |
| `SEND` | Send is pressed, or a spoken sentence was written down | `text`, `spokenIn?` |
| `INTAKE_OK` | `/v1/intake` answered 200 | `facts` (see `readIntake`) |
| `INTAKE_FAIL` | `/v1/intake` failed, for any reason | `spent?`: `visitor`, `address` or `site` when the API answered 402 because that allowance is used up (2.9) |
| `NO_BUSINESS` | The chip is tapped | nothing |
| `CHOOSE` | A "which is closest" choice is tapped | `choice`: its index, or `null` for "None of these" |
| `SET_STATE` | A state is picked in the state box | `state`, a two-letter code |
| `SKIP_STATE` | "Skip" is tapped | nothing |
| `SET_EXPORTS` | "Yes" or "Not yet" is tapped | `exports`: boolean |
| `GO` | "Show my plan" is tapped | nothing |
| `BACK` | "Change" beside the product in `asking` | nothing |
| `EDIT` | "Change" beside the state or the export answer; `null` closes it again ("Keep …") | `question`: `state`, `exports` or `null` |
| `MIC` | A mic button is tapped: at the box, beside a question, or after `unheard` | nothing |
| `MIC_OFF` | A tapped listen got no microphone | nothing |
| `QUIET` | Listening ended and nobody spoke. Nothing was sent anywhere | nothing |
| `CLIP` | A recording with speech in it ended (a pause, "Stop and send", or the time limit). The hook holds the audio | nothing |
| `HEARD` | `/v1/intake/voice` answered 200 | `text`, `spokenIn` |
| `VOICE_FAIL` | `/v1/intake/voice` failed, for any reason | `spent?`, as on `INTAKE_FAIL` |
| `CLOSE` | "Cancel"; the page was hidden; a listen the machine opened by itself could not start; the state box was tapped while the microphone was open (the person chose to type) | nothing |
| `CONTINUE` | "Continue" on the banner | nothing |
| `START_AGAIN` | "Start again" on the banner | nothing |
| `PLAN_OK` | `/v1/plan` answered 200, or the answer was already in memory (2.7) | `plan`: `asOf`, `actions`, `names` |
| `PLAN_FAIL` | `/v1/plan` failed | `reason`: `bad` (HTTP 400) or `down` (anything else) |
| `RETRY` | "Try again" | nothing |
| `TICK` | A step's tick box changes | `id`, `done`, `on` (today, `YYYY-MM-DD`) |
| `ADOPT` | "Use this as my plan" on a shared plan | `on` (today, `YYYY-MM-DD`) |

"Change" on the plan page is a link to `/{lang}/?change=1`, followed inside the site without a page load (2.13). It is not an event: the home page starts at `boot` and row 1 reads `change=1`.

### 2.3 Context

```ts
interface Context {
  lang: string;
  page: "home" | "plan";
  saved: Saved;          // exactly what the machine stores on the device
  draft: Draft;          // answers being collected on home, or the plan being shown
  text: string;          // the sentence last sent. Memory only. Never stored.
  spokenIn: string;      // the language speech recognition heard, or ""
  problem: Problem | null;
  shared: boolean;       // the plan on screen came from a link and is not the saved one
  theirs: string[];      // the steps ticked in that link: the sender's progress, shown and not saved. Empty unless shared
  loaded: PlanSummary | null;
  voice: boolean;        // the person started with the microphone: the questions that follow are listened for
  auto: boolean;         // the microphone was opened by the machine after an answer, not by a tap
  editing: "state" | "exports" | null;   // an answer reopened with "Change"
  turns: Turn[];         // the last 6 things heard, with the question each answered. Memory only. Never stored.
  unchecked: boolean;    // the plan was opened from words the person has not seen read back: one sentence, or a spoken last answer
}
// Turn = { asked: "product" | "state" | "exports"; heard: string; ok: boolean }
```

`saved` and `draft` are separate on purpose. The draft becomes `saved` only at a commit (2.7).
`turns` and `text` hold what was typed or said. They never leave memory: not to storage, not to analytics.

### 2.4 Guards

Every guard is a named pure function. A row's guard is one name, or names joined by ` & ` (all must hold).

| Guard | True when |
|---|---|
| `always` | Always |
| `onHome` | `event.page === "home"` |
| `onPlan` | `event.page === "plan"` |
| `wantsChange` | `event.query.change === "1"` and `hasSubject(event.saved)` |
| `noSubject` | On `/plan`: the query is not a valid plan and nothing is saved (2.6) |
| `noBusiness` | On `/plan`: the plan to show has stage `no_business` |
| `canSend` | The trimmed text has 3 to 1200 characters |
| `hasSaved` | `hasSubject(ctx.saved)` |
| `notBusiness` | `event.facts.isBusiness` is false |
| `factsEmpty` | `event.facts` has no product and no pending choice |
| `canChoose` | `draft.pending` is not empty, and `choice` is `null` or a valid index |
| `leavesNone` | After this choice the draft has no product and no pending choice |
| `completes` | `complete(draft)` was false before the event and is true after it. A `HEARD` event is read as the tap it stands for (2.11) |
| `complete` | `complete(ctx.draft)` |
| `validState` | `event.state` is in `STATES` |
| `asksExports` | `draft.stage !== "no_business"` |
| `bad` | `event.reason === "bad"` |
| `own` | Not `shared`, and `event.id` is in `saved.plan.actions` |
| `shared` | `ctx.shared` |
| `answering` | The draft has a product, a pending choice, or stage `no_business` |
| `mustAsk` | Something still has to be shown to the person before a plan opens: the intake answer leaves a "which is closest" choice, or it does not carry all of a settled product, a state and the export answer, or a plan is already saved on this device |
| `silent` | The next thing on screen is not asked by voice: not `voice`, or a "which is closest" choice is pending, or every answer is in (the last check is always a tap) |
| `canSpeak` | `voice`, and `asks(ctx)` is `state` or `exports` |
| `canEdit` | `question` is `null`, or `state` and the state was answered, or `exports` and a stage other than `no_business` is set |
| `saidNothing` | The trimmed text has fewer than 2 characters (fewer than 3 when not `answering`) |
| `hearsState` | `asks(ctx)` is `state` and the text names exactly one state (2.11) |
| `hearsExports` | `asks(ctx)` is `exports` and the text is clearly yes or clearly no (2.11) |
| `leavesOpen` | After this answer the draft is still not complete |

`complete(draft)` is true when: no pending choice, the state was answered or skipped, a stage is set, and there is a product or the stage is `no_business`.

`hasSubject(saved)` is true when the stage is `no_business`, or a stage is set and there is at least one product.

### 2.5 Diagram

```mermaid
stateDiagram-v2
  [*] --> boot
  boot --> asking: INIT [onHome & wantsChange]
  boot --> start: INIT [onHome]
  boot --> plan_empty: INIT [onPlan & noSubject]
  boot --> plan_hold: INIT [onPlan & noBusiness]
  boot --> plan_loading: INIT [onPlan]

  start --> asking: PICK
  start --> sending: SEND [canSend]
  start --> start: SEND (too short)
  start --> asking: NO_BUSINESS
  start --> to_plan: CONTINUE [hasSaved]
  start --> start: START_AGAIN [hasSaved]
  start --> listening: MIC

  sending --> start: INTAKE_OK [notBusiness]
  sending --> start: INTAKE_OK [factsEmpty]
  sending --> asking: INTAKE_OK [mustAsk & silent]
  sending --> listening: INTAKE_OK [mustAsk]
  sending --> to_plan: INTAKE_OK
  sending --> start: INTAKE_FAIL

  asking --> start: CHOOSE [canChoose & leavesNone]
  asking --> to_plan: CHOOSE [canChoose & completes]
  asking --> asking: CHOOSE [canChoose]
  asking --> to_plan: SET_STATE [validState & completes]
  asking --> asking: SET_STATE [validState]
  asking --> to_plan: SKIP_STATE [completes]
  asking --> asking: SKIP_STATE
  asking --> to_plan: SET_EXPORTS [asksExports & completes]
  asking --> asking: SET_EXPORTS [asksExports]
  asking --> to_plan: GO [complete]
  asking --> start: BACK
  asking --> asking: EDIT [canEdit]
  asking --> asking: PICK
  asking --> sending: SEND [canSend]
  asking --> listening: MIC [canSpeak]

  listening --> transcribing: CLIP
  listening --> unheard: QUIET
  listening --> mic_off: MIC_OFF
  listening --> asking: CLOSE [answering]
  listening --> start: CLOSE
  transcribing --> unheard: HEARD [saidNothing]
  transcribing --> to_plan: HEARD [hearsState & completes]
  transcribing --> listening: HEARD [hearsState & leavesOpen]
  transcribing --> asking: HEARD [hearsState]
  transcribing --> to_plan: HEARD [hearsExports & completes]
  transcribing --> listening: HEARD [hearsExports & leavesOpen]
  transcribing --> asking: HEARD [hearsExports]
  transcribing --> unheard: HEARD [answering]
  transcribing --> sending: HEARD
  transcribing --> unheard: VOICE_FAIL
  transcribing --> asking: CLOSE [answering]
  transcribing --> start: CLOSE
  unheard --> listening: MIC
  unheard --> asking: CLOSE [answering]
  unheard --> start: CLOSE
  mic_off --> asking: CLOSE [answering]
  mic_off --> start: CLOSE

  plan_loading --> plan_ready: PLAN_OK
  plan_loading --> plan_empty: PLAN_FAIL [bad]
  plan_loading --> plan_error: PLAN_FAIL
  plan_error --> plan_loading: RETRY
  plan_ready --> plan_ready: PLAN_OK (refreshed)
  plan_ready --> plan_ready: TICK [own]
  plan_error --> plan_error: TICK [own]
  plan_ready --> plan_ready: ADOPT [shared]
  plan_hold --> plan_hold: ADOPT [shared]
  plan_error --> plan_error: ADOPT [shared]

  to_plan --> [*]
  plan_empty --> [*]
```

Not drawn: a tap while the microphone is open (the rule in 2.1). It is `CLOSE`, then the tap's own row.

### 2.6 Transition table

This table is the machine. `flow.ts` exports the same rows as `TRANSITIONS`, and `transition()` works only from them, plus the one rule in 2.1 for a tap while the microphone is open.
For an event, the first row that matches the state, the event and the guard wins. If no row matches, nothing changes and the same object is returned.
`web/lib/flow.test.ts` reads the rows between the two markers below and fails if they differ from `TRANSITIONS`. Columns 1 to 5 are compared exactly, after the backticks are removed. A row's `from` is always one state.

<!-- transitions:start -->
| # | From | Event | Guard | To | What changes in the context |
|---|---|---|---|---|---|
| 1 | `boot` | `INIT` | `onHome & wantsChange` | `asking` | `saved` ← event. `draft` ← the whole saved plan, state marked answered. Typed mode (below) |
| 2 | `boot` | `INIT` | `onHome` | `start` | `saved` ← event. `draft` ← saved state and stage only (stage dropped if `no_business`), no product. State marked answered only if a plan is saved |
| 3 | `boot` | `INIT` | `onPlan & noSubject` | `plan_empty` | `saved` ← event |
| 4 | `boot` | `INIT` | `onPlan & noBusiness` | `plan_hold` | `saved`, `draft`, `shared`, `theirs` set by the entry rule below. `unchecked` ← event, unless shared |
| 5 | `boot` | `INIT` | `onPlan` | `plan_loading` | `saved`, `draft`, `shared`, `theirs` set by the entry rule below. `unchecked` ← event, unless shared |
| 6 | `start` | `PICK` | `always` | `asking` | `draft.products` ← [product]. Pending cleared. Stage dropped if it was `no_business`. `problem` cleared. Typed mode |
| 7 | `start` | `SEND` | `canSend` | `sending` | `text`, `spokenIn` ← event. `problem` cleared. Typed mode |
| 8 | `start` | `SEND` | `always` | `start` | `problem` ← `too_short` |
| 9 | `start` | `NO_BUSINESS` | `always` | `asking` | `draft.stage` ← `no_business`. Products and pending cleared. `problem` cleared. Typed mode |
| 10 | `start` | `CONTINUE` | `hasSaved` | `to_plan` | `draft` ← the whole saved plan. `saved` is not changed |
| 11 | `start` | `START_AGAIN` | `hasSaved` | `start` | `saved` ← no stage, no state, no products, no ticks, no plan. `draft` emptied. `problem` cleared. Typed mode |
| 12 | `sending` | `INTAKE_OK` | `notBusiness` | `start` | `problem` ← `not_business`. `text` kept |
| 13 | `sending` | `INTAKE_OK` | `factsEmpty` | `start` | `problem` ← `no_product`. State and stage from the facts merged into `draft`. `text` kept |
| 14 | `sending` | `INTAKE_OK` | `mustAsk & silent` | `asking` | Products and pending ← facts. State and stage from the facts merged into `draft`. `text` cleared. `editing` cleared |
| 15 | `sending` | `INTAKE_FAIL` | `always` | `start` | `problem` ← `intake_down`, or `spent_<scope>` when the event carries `spent`. `text` kept |
| 16 | `asking` | `CHOOSE` | `canChoose & leavesNone` | `start` | First pending choice dropped. `problem` ← `no_product` |
| 17 | `asking` | `CHOOSE` | `canChoose & completes` | `to_plan` | First pending choice settled. Commit |
| 18 | `asking` | `CHOOSE` | `canChoose` | `asking` | First pending choice settled, or dropped for "None of these" |
| 19 | `asking` | `SET_STATE` | `validState & completes` | `to_plan` | `draft.state` ← event, marked answered. Commit |
| 20 | `asking` | `SET_STATE` | `validState` | `asking` | `draft.state` ← event, marked answered |
| 21 | `asking` | `SKIP_STATE` | `completes` | `to_plan` | `draft.state` removed, marked answered. Commit |
| 22 | `asking` | `SKIP_STATE` | `always` | `asking` | `draft.state` removed, marked answered |
| 23 | `asking` | `SET_EXPORTS` | `asksExports & completes` | `to_plan` | `draft.stage` ← `exporting` or `not_exporting`. Commit |
| 24 | `asking` | `SET_EXPORTS` | `asksExports` | `asking` | `draft.stage` ← `exporting` or `not_exporting` |
| 25 | `asking` | `GO` | `complete` | `to_plan` | Commit |
| 26 | `asking` | `BACK` | `always` | `start` | Products and pending cleared. Stage dropped if it was `no_business`. `problem` cleared. `editing` cleared. `voice` kept |
| 27 | `plan_loading` | `PLAN_OK` | `always` | `plan_ready` | `loaded` ← event. Empty product names filled from `names`. If not shared: `saved.plan` ← `{asOf, actions}` and saved names filled |
| 28 | `plan_loading` | `PLAN_FAIL` | `bad` | `plan_empty` | nothing |
| 29 | `plan_loading` | `PLAN_FAIL` | `always` | `plan_error` | nothing |
| 30 | `plan_error` | `RETRY` | `always` | `plan_loading` | nothing |
| 31 | `plan_ready` | `TICK` | `own` | `plan_ready` | `saved.done[id]` ← `on`, or removed when `done` is false |
| 32 | `plan_error` | `TICK` | `own` | `plan_error` | The same |
| 33 | `plan_ready` | `ADOPT` | `shared` | `plan_ready` | Commit, with `saved.plan` ← `loaded`. The steps in `theirs` are added to `saved.done`, dated `on`. `shared` ← false, `theirs` emptied |
| 34 | `plan_hold` | `ADOPT` | `shared` | `plan_hold` | Commit. The steps in `theirs` are added to `saved.done`, dated `on`. `shared` ← false, `theirs` emptied |
| 35 | `plan_error` | `ADOPT` | `shared` | `plan_error` | Commit. The steps in `theirs` are added to `saved.done`, dated `on`. `shared` ← false, `theirs` emptied |
| 36 | `sending` | `INTAKE_OK` | `mustAsk` | `listening` | The same as row 14. `auto` ← true |
| 37 | `sending` | `INTAKE_OK` | `always` | `to_plan` | The same as row 14. Commit. `unchecked` ← true |
| 38 | `start` | `MIC` | `always` | `listening` | `voice` ← true. `auto` ← false. `problem` cleared |
| 39 | `asking` | `MIC` | `canSpeak` | `listening` | `auto` ← false. `problem` cleared |
| 40 | `asking` | `EDIT` | `canEdit` | `asking` | `editing` ← event (`null` closes it) |
| 41 | `listening` | `CLIP` | `always` | `transcribing` | nothing |
| 42 | `listening` | `QUIET` | `always` | `unheard` | `problem` ← `not_heard`. `auto` ← false |
| 43 | `listening` | `MIC_OFF` | `always` | `mic_off` | `voice` ← false. `auto` ← false. `problem` ← `mic_off` |
| 44 | `listening` | `CLOSE` | `answering` | `asking` | `auto` ← false. A microphone `problem` cleared |
| 45 | `listening` | `CLOSE` | `always` | `start` | The same |
| 46 | `transcribing` | `HEARD` | `saidNothing` | `unheard` | `problem` ← `not_heard`. `auto` ← false |
| 47 | `transcribing` | `HEARD` | `hearsState & completes` | `to_plan` | `draft.state` ← the state heard, marked answered. Turn added. `editing` cleared. Commit. `unchecked` ← true |
| 48 | `transcribing` | `HEARD` | `hearsState & leavesOpen` | `listening` | `draft.state` ← the state heard, marked answered. Turn added. `editing` cleared. `auto` ← true |
| 49 | `transcribing` | `HEARD` | `hearsState` | `asking` | `draft.state` ← the state heard, marked answered. Turn added. `editing` cleared. `auto` ← false |
| 50 | `transcribing` | `HEARD` | `hearsExports & completes` | `to_plan` | `draft.stage` ← `exporting` or `not_exporting`. Turn added. `editing` cleared. Commit. `unchecked` ← true |
| 51 | `transcribing` | `HEARD` | `hearsExports & leavesOpen` | `listening` | `draft.stage` ← `exporting` or `not_exporting`. Turn added. `editing` cleared. `auto` ← true |
| 52 | `transcribing` | `HEARD` | `hearsExports` | `asking` | `draft.stage` ← `exporting` or `not_exporting`. Turn added. `editing` cleared. `auto` ← false |
| 53 | `transcribing` | `HEARD` | `answering` | `unheard` | `problem` ← `not_matched`. Turn added, marked not understood. `auto` ← false |
| 54 | `transcribing` | `HEARD` | `always` | `sending` | `text`, `spokenIn` ← event. Turn added. `problem` cleared. `auto` ← false |
| 55 | `transcribing` | `VOICE_FAIL` | `always` | `unheard` | `problem` ← `voice_down`, or `spent_<scope>` when the event carries `spent`. `auto` ← false |
| 56 | `transcribing` | `CLOSE` | `answering` | `asking` | `auto` ← false. A microphone `problem` cleared |
| 57 | `transcribing` | `CLOSE` | `always` | `start` | The same |
| 58 | `unheard` | `MIC` | `always` | `listening` | `problem` cleared. `auto` ← false |
| 59 | `unheard` | `CLOSE` | `answering` | `asking` | `problem` cleared |
| 60 | `unheard` | `CLOSE` | `always` | `start` | `problem` cleared |
| 61 | `mic_off` | `CLOSE` | `answering` | `asking` | `problem` cleared |
| 62 | `mic_off` | `CLOSE` | `always` | `start` | `problem` cleared |
| 63 | `plan_ready` | `PLAN_OK` | `always` | `plan_ready` | The same as row 27: the plan was read again behind the page |
| 64 | `asking` | `PICK` | `always` | `asking` | The same as row 6: the product reopened with "Change" is replaced; state and exports answers are kept |
| 65 | `asking` | `SEND` | `canSend` | `sending` | The same as row 7 |
<!-- transitions:end -->

**Typed mode** (rows 1, 6, 7, 9, 11): `voice` ← false, `auto` ← false, `editing` ← null, `turns` ← []. Typing, picking a match or the chip ends a conversation by voice, and nothing heard is kept.

Rows 17 to 25 also clear `editing`.

**The three ways an intake answer can go on (rows 14, 36, 37).**

| The answer | Typed | Started with the microphone |
|---|---|---|
| Leaves a "which is closest" choice | `asking`, the choice (row 14) | the same |
| Leaves the state or the export answer open | `asking`, that one question (row 14) | `listening` for that one question (row 36) |
| Gives all three facts, nothing saved on the device | `to_plan` (row 37) | the same |
| Completes the draft, but a plan is saved, or the state or the stage was remembered and not said | `asking`, the facts and "Show my plan" (row 14) | the same |

**Why the recorder cannot loop or stay open.** The machine enters `listening` by itself only on rows 36, 48 and 51, and each needs an answer to have just been understood. Every other way in is a tap (`MIC`). `flow.test.ts` walks every state the machine can reach using only the events the hook sends: there is no cycle, and the microphone opens at most twice without a tap (the state, then the export answer). After nothing heard, no match, a failure, a refusal or any tap, the machine waits for a tap. A recording also ends by itself: on a pause, when nobody speaks, and at the time limit (2.7).

**Why an answer sometimes moves on and sometimes does not.**
An answer, tapped or spoken, moves to `/plan` only when it answers the last open question (`completes`).
If everything was already answered (a returning visitor's remembered answers, or the person came through "Change"), an answer only changes that fact. The page then shows the facts and "Show my plan" (`GO`).
"Show my plan" is visible in `asking` whenever `complete(draft)` is true and no answer is reopened.

**Entry rule for `/plan` (rows 3 to 5).**
`parseQuery(query)` gives a draft when `stage` is one of the three stages and, unless the stage is `no_business`, `code` holds 1 to 3 codes of 6 or 8 digits separated by commas. An unknown `state` is dropped, not an error.

| Query | Saved plan | Draft | `shared` | `saved` |
|---|---|---|---|---|
| valid | none | from the query | false | committed from the query (the link is adopted), and the link's ticks are added to `saved.done`, dated `on` |
| valid | the same stage, state and codes, and every tick in the link is ticked here | from `saved`, with its names | false | unchanged |
| valid | the same, and the link has a tick this device does not | from `saved`, with its names | true | unchanged |
| valid | a different one | from the query | true | unchanged |
| not valid | present | from `saved` | false | unchanged |
| not valid | none | none: `noSubject` | false | unchanged |

Two plans are the same when stage, state and the ordered list of `code ?? hs6` are equal.

**Ticks in a link.** `parseDone(query)` reads `done`: at most 6 step ids separated by commas, each at most 40 characters and matching `^[a-z0-9-]+$`, repeats removed. If one part is not an id, or there are too many, no tick is read; the plan still opens. A `no_business` link carries none. `theirs` is that list when `shared`, otherwise empty. Ticks from a link are only ever added: a tick saved on the device keeps its day and is never removed by a link.

**Merging intake facts (rows 13 and 14).**

- `state` ← `facts.state ?? draft.state`. Marked answered if it was already, or if the facts carry a state.
- `stage` ← `exporting` or `not_exporting` when `facts.exports` is set. Otherwise the draft's stage, except that `no_business` is dropped.

**Commit.** `saved` ← the draft's stage, state and products. `saved.done` is kept. `saved.plan` is kept only if the plan is the same as before; otherwise it is removed until `PLAN_OK`.

### 2.7 Effects, persistence and navigation

The hook `web/lib/useFlow.ts` is the only code that touches storage, the network, the microphone and the router. It does four things.

**On entering a state** it runs `effect(flow)`:

| State entered | Effect |
|---|---|
| `sending` | `{type: "intake"}`: `POST /v1/intake` with `{text, language: spokenIn, reply: "en", owner_language: "", asked: "", history: []}`. Then `INTAKE_OK` with `readIntake(json)`, or `INTAKE_FAIL` (with `spent` from `readSpent` on a 402). Client timeout 30 s |
| `listening` | `{type: "listen", ask, auto, maxMs}`: open the microphone for one answer through `lib/recorder.ts`, with the start tone, the pause that ends a recording and the nobody-spoke check of `lib/listen.ts` (times from `/v1/settings`, read once per page). `maxMs` is 30 s for the product and 10 s for a follow-up. It ends with `CLIP` (the hook keeps the audio), `QUIET` or `MIC_OFF`. On leaving the state for any other reason the recorder and the microphone are stopped and the audio is dropped |
| `transcribing` | `{type: "voice"}`: `POST /v1/intake/voice` with the audio just recorded. Then `HEARD`, or `VOICE_FAIL` (with `spent` on a 402). Client timeout 20 s |
| `to_plan` | `{type: "goto", path: "plan/"}`: get the plan answer into memory (below), then `router.push("/{lang}/plan/")`. The move happens as soon as the answer is there, and after 1.5 s at the latest. No wait for `no_business` |
| `plan_loading` | `{type: "plan", body}`: the plan answer for `planRequest(ctx)`. If it is already in memory, `PLAN_OK` is sent before the first paint. Otherwise the running request is joined, or one is started. Then `PLAN_OK`, or `PLAN_FAIL`. Client timeout 15 s |
| any other | none |

`reply: "en"` and the empty history are deliberate: one turn, and no paid translation of the answer.

Five rules for the microphone, in the hook and the recorder:

1. The page hidden, or the component gone, while `listening`: `CLOSE`.
2. On a listen the machine opened by itself (`auto`), a refused microphone or a browser that gives no sound level sends `CLOSE` and records nothing. The question stays on screen with the mic button and no error. Only a tapped listen can end in `MIC_OFF`.
3. `lib/listen.ts` reports `working: false` when its sound reader is not running, and then judges nothing. Before this, a reader the phone had paused read silence and said "nobody spoke".
4. A listen the machine would open by itself is not opened while the page is hidden: `CLOSE` at once, and the question waits with its mic button. Without this, a person who answered and switched away while the words were written down had the next question record the room behind a hidden page.
5. If the browser gives a microphone but will not start a recorder on it, the microphone is closed and the ending is the same as no microphone (`MIC_OFF` after a tap, `CLOSE` otherwise). The page never sits on "Listening…" with an open microphone and nothing being recorded.

The sound reader made inside the first tap on the mic is kept and used again for the listens that follow, because a phone lets a page start one only from a tap.

**Getting the plan ready (`lib/planCache.ts`).** `POST /v1/plan` reads the database only and costs nothing, so the page asks early and keeps the answer in memory, keyed by the request body, for 10 minutes. A failed request is not kept.

| When | What is asked for |
|---|---|
| `asking` (or a microphone state over it) with one open question, the export answer | both possible plans: `exporting` and `not_exporting` |
| `asking` with every answer in | that plan |
| `to_plan` | that plan, if it is not there yet |
| Home with a saved plan, and any page that shows the plan bar | the saved plan, when the browser is idle |

`prepares(flow)` in `flow.ts` gives the first three rows. The state question is not prepared for: it has 37 possible answers.
When `/plan` shows an answer from memory that is older than one minute, it asks again behind the page and swaps the new answer in (row 63). A failure there changes nothing.
The full answer is never written to storage. A page opened cold (a bookmark, a reload) shows the static page, then the plan after one request.

**When `ctx.saved` changes** (and the state is not `boot`) it writes the machine's keys to the profile.

| Row | Keys written |
|---|---|
| 17, 19, 21, 23, 25, 37, 47, 50 (commit on home) | `stage`, `state`, `products`; `plan` removed if the plan changed |
| 11 (`START_AGAIN`) | `stage` and `state` removed; `products` `[]`; `done` `{}`; `plan` removed |
| 4, 5 with an adopted link | `stage`, `state`, `products`; `done` when the link carries ticks |
| 27, 63 (`PLAN_OK`, own plan) | `plan`; product names filled if they were empty |
| 31, 32 (`TICK`) | `done` |
| 33, 34, 35 (`ADOPT`) | `stage`, `state`, `products`, `plan`; `done` when the link carries ticks |

The machine never writes `iec`, `checked` or `form`. `IecCheck` owns the first two keys. A licence the plan names (not a rule that only changes often) is ticked like a step: its id is kept in `plan.needs` beside `plan.actions`, its tick in `done`, and it travels in `done=` of a shared link (at most 18 ids). Ticks an older build kept under `held` are read into `done`. `RelayCheck` (a drug licence number inside `PlanView`, the Udyam number in the plan's "More") owns no key: the number typed and the official site's answer stay in memory and are gone on reload. `BusinessForm` owns `form`, the legal form of the business (lib/businessForm.ts): picked by the owner, or read in the browser from a GST number or PAN that is not stored or sent.
Nothing typed or spoken is ever written: not `text`, not `turns`, not the audio. See 3.1 for what a product name may be.

**On `plan_ready` and `plan_hold`**, and again when `shared` changes there, it sets the address to `/{lang}/plan/?` + `shareQuery(draft, theirs)` with `history.replaceState`, so copying the address shares the plan. For an own plan `theirs` is empty and the address carries no ticks: a reload after unticking a step must not read old ticks back. For a plan opened from a link the sender's ticks stay in the address, so a reload shows the same thing; after `ADOPT` they leave it. On the public site that address sits under the site's base path (`base()` in `web/lib/paths.ts`; Next.js adds the base path to its own links and router moves, never to an address written by hand). The page is reached at the bare `/{lang}/plan/`, which is the address the browser fetched ahead, and reads the plan from what was just saved.

**Starting again on the same page.** `useFlow` also returns `again()`: the machine goes back to `boot` and `INIT` is sent with the address as it is now. The plan page uses it for "Back to my plan" and when the browser's Back or Forward changes the address without leaving `/plan`. It is not an event and has no row.

`shareQuery(draft, done = [])` is `code=<codes joined by ",">&stage=<stage>&state=<state>&done=<step ids joined by ",">`. `code` is left out for `no_business`. `state` is left out when skipped. `done` is left out when the list is empty, and always for `no_business`.

**"Share my plan"** (`PlanView`, on an own plan in `plan_ready` and `plan_hold`) is not an event: it changes nothing in the machine. It builds the page's origin + the base path + `/{lang}/plan/?` + `shareQuery(draft, ticked(saved))`, for example `https://www.dhruvagarwal.in/sarvam/ineuro/en/plan/?code=610910&stage=not_exporting&state=TN&done=dgft-account,iec-apply`. A tap always copies that link to the clipboard and says "Link copied" (`role="status"`). Where the device has a share sheet (`navigator.share`) it opens too, in the same tap, after the copy has started; closing the sheet shows no error, because the link is already copied. Where the copy fails it shows the link in a box to copy by hand. The link holds product codes, the stage, the state code and step ids. It never holds a product name, anything typed or said, or anything `IecCheck` keeps.

### 2.8 How people enter the machine

| Who | Address | Rows | Result |
|---|---|---|---|
| First visit | `/{lang}/` | 2 | `start`, empty draft |
| Returning visitor | `/{lang}/` | 2 | `start` with the banner. State and stage are remembered for the next pick |
| Returning, "Continue" | banner | 10 | `to_plan`, then `/plan` loads the saved plan |
| "Change" on the plan | `/{lang}/?change=1` | 1 | `asking`: the three facts, each with "Change", and "Show my plan" |
| After the questions | `/{lang}/plan/` | 4 or 5 | The plan just saved. `unchecked` when it came straight from a sentence, or when the last answer was spoken |
| "My plan" bar | `/{lang}/plan/` | 4 or 5 | From the saved plan |
| Shared link, nothing saved | `/{lang}/plan/?code=…&stage=…`, with `&done=…` from "Share my plan" | 4 or 5 | The link becomes this device's plan, with the ticks it carries |
| Shared link, another plan saved | the same | 4 or 5 | `shared`: tick boxes are disabled and show the sender's ticks, a bar offers "Use this as my plan" and "Back to my plan" |
| Shared link to the plan saved here | the same | 4 or 5 | The own plan, if every tick in the link is ticked here. Otherwise `shared`, as above: the sender is further on |
| `/plan` with nothing | `/{lang}/plan/` | 3 | `plan_empty` |

### 2.9 Errors and offline

| What fails | State after | What the person sees |
|---|---|---|
| The match lookup (network, 404, 429, 5xx) | `start` (no event) | Matches from the published list `/catalog/deals/eu-tariff.json`, the way `TariffSearch` does it. If that fails too: "The list is not loading. Check your connection." |
| No match for the words | `start` (no event) | "Nothing matches that yet…" (see 6.4) |
| `/v1/intake` fails (503 no key, 502, 429, network, timeout; also the Worker's 502 `api_offline` and 403 `cross_site`) | `start`, `intake_down` | The message, the sentence back in the box, and the matches for it |
| `/v1/intake` answers 402 `budget_exhausted` (an allowance for the paid routes is used up: this browser's, this network's for today, or the whole site's for today) | `start`, `spent_visitor`, `spent_address` or `spent_site` | Who reached the limit, and that typing one or two words and picking from the list still works. The sentence stays in the box with its matches. Nothing is sent again by itself |
| `/v1/intake` says it is not a business | `start`, `not_business` | The message. The chip stays visible |
| `/v1/intake` finds no product, or "None of these" leaves none | `start`, `no_product` | The message and the box |
| Text shorter than 3 characters | `start`, `too_short` | The message |
| No microphone on a tapped listen (refused, none, no recorder) | `mic_off`, `mic_off` | The message. At the box: type instead. At a question: the choices to tap. Nothing more is listened for until the person taps the mic at the box again |
| No microphone on a listen the machine opened | the state under (`CLOSE`) | No message. The question and its mic button |
| Nobody spoke | `unheard`, `not_heard` | The message and the mic button. Nothing was sent |
| The words do not answer the question | `unheard`, `not_matched` | "We heard “…”", the choices, the mic button. Never a guess |
| `/v1/intake/voice` fails (503 no key, 502, 429, network, timeout) | `unheard`, `voice_down` | The message, and the box or the choices |
| `/v1/intake/voice` answers 402 `budget_exhausted` | `unheard`, `spent_<scope>` | The same message as for a sentence: at the box it ends with typing and picking, beside a question with "Tap your answer below" |
| `/v1/plan` answers 400 | `plan_empty` | Link to home |
| `/v1/plan` fails any other way | `plan_error` | Strip, message, "Try again". For an own plan with saved steps: the steps with working tick boxes. No insight |
| Storage is blocked | as normal | Writes fail silently. The plan still opens, because the address carries it. No banner on home |

### 2.10 Derived values

These are pure functions in `flow.ts`. Components use them and add no rule of their own.

| Function | Result |
|---|---|
| `asks(ctx)` | The one thing on screen to answer: `product` when not `answering`; else `closest` if a choice is pending (the first one only); else `editing` if an answer is reopened; else `state` if it is open; else `exports` if it is open (never for `no_business`); else `confirm`. `asking` draws only that one block. This replaces `questions` and `nextQuestion` |
| `answering(draft)` | See 2.4 |
| `prepares(flow)` | The plan requests the next tap can need (2.7) |
| `complete(draft)` | See 2.4 |
| `hasSubject(saved)` | See 2.4 |
| `progress(saved)` | `{done, total}` over `saved.plan.actions`, or `null` when there is no saved plan or it has no steps |
| `readIntake(res)` | The facts of an intake answer (3.2) |
| `planRequest(ctx)` | `{stage, codes: products.map(p => p.code ?? p.hs6), state: draft.state ?? "", lang}` |
| `shareQuery(draft, done)` | See 2.7 |
| `ticked(saved)` | The ids in `saved.plan.actions` that are in `saved.done`, in the plan's order: what "Share my plan" puts in `done` |
| `parseDone(query)` | The step ids a link says are ticked (2.6) |

**Already answered: do not ask.** `asking` has two parts.

1. **What we understood.** One row per known fact, each with "Change": the product (or "No business yet"), the state once answered ("State not given" when skipped), the export answer once given. "Change" beside the product is `BACK`; beside the other two it is `EDIT`.
2. **The one open question**, from `asks(ctx)`. There is never a form for a fact that is known, and never two questions at once. A reopened answer shows its question alone, with "Keep <answer>" (`EDIT null`).

When nothing is open the second part is "Is this right?" and "Show my plan". The same screen serves a sentence, a pick, "Change" on the plan, and a returning visitor.

### 2.11 Reading a spoken answer in code (`web/lib/hear.ts`)

Pure functions, no model call. A follow-up answer costs one transcription and nothing else.

**What arrives.** `/v1/intake/voice` returns the speaker's own language in its own script, with English words left in Latin letters. It is not an English translation. A state can arrive as "Tamil Nadu", "तमिलनाडु" or "தமிழ்நாடு". Which form the service picks was not checked (no paid call), so all are handled.

**Method.** Unicode lays Devanagari, Bengali, Gurmukhi, Gujarati, Odia, Tamil, Telugu, Kannada and Malayalam on one grid, so one small table turns any of them into rough Latin letters. Names are then compared on keys:

- a **loose key** (the unwritten "a" and vowel length ignored; k/g, t/d, p/b, s/j not told apart, because Tamil writes each pair with one letter), trusted only at five letters or more;
- a **firm key** (the same without merging those pairs) for four-letter keys such as Bihar, Kerala and Odisha, so "bahar" (outside), "karela" and "desh" do not match;
- **letter for letter** for the shortest: Goa, Assam, Diu, Leh.

The table holds the 36 English names, old names (Orissa, Pondicherry, Uttaranchal, Bombay, Madras), romanised local names (dilli, paschim banga, keralam), parts said alone (Andhra, Kashmir, Bengal), and about 110 towns that lie in one state only ("Hyderabad" is the likeliest answer to the state question).

**A key match is not enough by itself.** A key throws most of a word away, and word lists run through the matcher (English, Hindi, Bengali, Telugu, Gujarati) showed ordinary words landing on places: "daily", "delay" and "tile" on Delhi, "measure" on Mysore, "temporary" on Dimapur, "funding" and "founder" on Pondy, "अगर" (if) on Agra, "बैंगलोर" on West Bengal, Bengali "দিলে" (gave) on Delhi. So:

- **A word in Latin letters, and any match on a short name's firm key, must also be spelt nearly as a listed spelling**, vowels kept: one letter out for a name of up to seven letters, two up to eleven, three beyond. "Maharastra", "Uttrakhand", "Banglore" and "हरयाणा" pass. "daily" does not.
- **The unwritten "a" after the last letter of a word is not counted** in Hindi, Marathi, Bengali, Punjabi and Gujarati, when a short place name is compared letter for letter. "अगर" is "agar" and "आगरा" is "agara".
- **A key that only a Tamil spelling gives is used for Tamil words only.** Tamil writes k/g, t/d and p/b with one letter each, so "பீகார்" (Bihar) has the key of Hindi "फ़िक्र" (worry).
- **"Pondy" must be said letter for letter.** Its key is Telugu "పొందిన" (received).
- **Thirteen Hindi words are never a place**, compared as written: forms of "गुजरता" (passes) and "दिलाया" (got it for someone), "डेली", "ढीली", "दिली". They hold a place's sounds with the vowels in another order, which no key here can tell apart.
- Bangalore is listed for Karnataka in Hindi and Gujarati letters, so it is never left for "Bengal" to pick up.
- The joiners some scripts put inside a word (U+200C, U+200D) are dropped before the words are split.

**Rules.**

- **A spoken answer answers only the question on screen.** "हाँ, गुजरात" to the state question sets Gujarat and does not mean "yes, I export".
- Longest name first, and a word is used once. Exactly one state: that state. None, or two ("Delhi and Haryana", "Noida, near Delhi"): not matched.
- Letter forms (UP, MP, AP, HP, TN, J&K, "यूपी") count only in an answer of four words or fewer, compared as they are written and never by their sounds, and only when the short form is the whole answer or is written in capitals. "UP" and "I am from UP" are Uttar Pradesh. "speak up", "what's up" and "aap kaun" are not a state. "UK" is never accepted by voice: it is also a country. The state box does offer Uttarakhand for "uk", because there the person picks.
- A single word in an Indian script that begins with a long name and ends in one of the listed endings is that name ("ಕರ್ನಾಟಕದಿಂದ", "ગુજરાતમાં", "महाराष्ट्रात", "தமிழ்நாட்டில்", "కర్ణాటకలో", "গুজরাটে"). The list is the case endings of Kannada, Gujarati, Marathi, Tamil, Malayalam, Telugu, Bengali, Odia and Assamese as the key shows them. A word in Latin letters is never read this way: English joins nothing to a name.
- Yes and no words cover English, Hindi, Marathi, Bengali, Assamese, Tamil, Telugu, Kannada, Malayalam, Gujarati, Punjabi and Odia, in their scripts and romanised. A word that means something else elsewhere counts only in its own language, using the language the speech service reported: Marathi "हो", Tamil "ஆம்", Malayalam "അതെ" (its sounds are Hindi "आते", they come, and English "ate"), Gujarati "નથી" (Bengali "নথি" is a document), and "ya" in English only (Hindi "या" is "or", Bengali "যা" is "go").
- An answer with a question mark in it is not read as yes or no. The export question itself holds the word "already", so a person who says the question back would otherwise be heard as a yes.
- "No" beats a polite "ji" ("जी नहीं" is no). A clear yes together with a no is not an answer. Hindi "na" counts only as the first word ("करते हैं ना" is a tag, not a refusal).
- **Not sure means not matched** (row 53): the words heard are shown, the choices are shown, and the microphone waits for a tap. The code never guesses and never asks the model. "Not sure", "I do not know", "pata nahi" and "मालूम नहीं" all carry a "no" word; a word of someone who is not sure (sure, know, idea, maybe, pata, maloom, shayad) makes the whole answer unread. "OK" alone is not a yes.
- An answer of more than 40 words is not read.

**What is not asked by voice.** "Which is closest" (tariff wording cannot be matched reliably) and the last check, "Is this right?" (a tap on "Show my plan" is quicker than a transcription and cannot be misheard). A follow-up that also names a product is not sent to the intake: that would be three or four paid requests for a question with a one-tap answer, and "Change" beside the product already covers a wrong product.

**Known gaps, all of which show the choices:** a state name with a long ending in Malayalam ("കേരളത്തിൽ") or an ending that is not listed ("தமிழ்நாட்டிலிருந்து", "ગુજરાતથી"); a statement with no yes or no word ("export karte hain"); "skip" or "don't know" said aloud; towns outside the list; a short form in small letters inside a sentence ("i am from up").

**Known wrong readings that are left** (each found by the word lists, each rare as an answer to the question asked): "deli" and "dilly" as Delhi; "erode" and "थाने" (police station) as their towns; "दामन", "संदिग्ध", "शृंगार" and a few hundred other rare dictionary words in Bengali, Telugu and Gujarati whose key is a place's; "not only India" and "why not" as a no; "already" anywhere in a statement as a yes; "बंगला" (bungalow) as West Bengal. The plan strip is marked "This is what we understood" after a spoken last answer, so a wrong reading can be caught there.

**The questions are not spoken by the page.** The old conversational mode did not speak by itself either: it had a "Listen" button that called the paid speech route. Here the button "Listen to the question" uses the browser's own voice (`speechSynthesis`), costs nothing, is shown only in a conversation by voice and only when the browser has a voice for the wording's language, and closes the microphone first so the page does not hear itself. The other way round too: when the microphone opens, the page stops speaking. Its export question has the word "already" in it, which the matcher reads as a yes.

### 2.12 The state box (`web/components/StatePicker.tsx`)

A text box that filters all 36 states and union territories. No `<select>`, no row of chips.

- `<input role="combobox" aria-labelledby="q-state" aria-controls="state-list" aria-expanded aria-autocomplete="list" aria-activedescendant>` with text of at least 16px, and `<ul role="listbox" id="state-list">` of `<li role="option" id="state-opt-<code>" aria-selected>` rows at least 48px high, drawn in the page under the box (no floating layer).
- **Empty box:** the eight `COMMON_STATES` as options, under "Often picked", two to a row so that all of them fit on a phone screen. No option is active, so Enter picks nothing by accident.
- **Typing:** `filterStates(text, name)` from `hear.ts` over all 36, at most 8 shown, the first one active. Order: the code or its letters ("up", "tn", "mp", also typed as "u.p." or "j&k"), then names that start with the text, then a word that starts with it, then a spelling-tolerant start, then old names and towns ("orissa", "pondy", "surat"), then names that contain it. It matches the page-language name, the English name and the spellings table.
- **Keys:** Down and Up move and wrap. Home and End. Enter picks the active option (`SET_STATE`), never while a keyboard is composing a letter. Escape clears the text. Tab leaves without picking.
- A `role="status"` line says how many states match, or "No state matches “…”. Check the spelling, or tap Skip."
- "Skip" is a quiet button after the list. When the answer is being changed, "Keep <state>" sits beside it and the state chosen before carries a tick.
- When the question appears, focus goes to its heading, not into the box, so a phone keyboard does not cover the choices.
- When the box is tapped on a touch screen, the page scrolls so the box is at the top. The keyboard takes the lower half of a phone screen; the matches under the box then stay above it. Not with a mouse.
- What is typed lives in the component. The box starts empty each time the question is asked.

### 2.13 Moving between screens

The owner's report was that moving through the flow "looks as if the page is reloading". It was measured before anything was changed (headless Chrome, 390 by 844, `next dev`). Three causes were real:

1. Two taps did reload the whole page: "Change" on the plan, and the language menu.
2. The last answer led through four screens in a row ("Opening your plan…", a title with one grey bar, a strip with two grey blocks, the plan), with the footer jumping into view and out again.
3. Content arrived into space nobody had kept for it: the resume banner above the box, the plan bar, the match list above the chip.

A fourth part ships nowhere: `next dev` compiles a page on its first visit and never fetches links ahead.

**The rules that follow from it.**

1. **No page load inside the flow.** Every move is a client move (`<Link>` or the router): the last answer, "Continue", "Change", "Back to my plan", the plan bar, the header, the language menu. The language menu keeps the query string, so a shared plan keeps its product. The browser walk (9.2, check 27) fails if a second document loads.
2. **Never paint a screen that the next one replaces within a second.** `INIT` and the effects run before the first paint (`useLayoutEffect`), so `boot` is painted only as the static page of a cold load. `to_plan` holds the screen it came from. The plan page goes from `boot` through `plan_loading` to `plan_ready` before its first paint when the answer is in memory.
3. **Prepare while the person is still answering** (2.7): the plan route is fetched ahead from home, and the plan answer is asked for as soon as it can be.
4. **Nothing shown for under a quarter of a second.** The plan skeleton and "Opening your plan…" appear only if the wait lasts 250 ms.
5. **Keep the space.**
   - `main` is at least one screen tall, so the footer never comes into view during a move.
   - The skeleton has the plan's shape, the same one for `boot` and `plan_loading`.
   - The resume banner and the plan bar are in the static page. A small inline script in `<head>` (`lib/mark.ts`, written out by `PlanBar`) reads the profile and sets `data-plan` on `<html>` before the first paint; the stylesheet shows or hides both from that mark. `PlanBar` keeps the mark right afterwards.
   - The product box is two lines tall from the first paint, for its placeholder.
   - Room is made on the person's own tap or keystroke and then kept: four lines in the box once the mic was tapped, and half a screen for the matches once anything was typed or said. What arrives later lands in that room.
   - The chip sits above the matches. On the way to the plan the home screen is held exactly as it was: a plan saved a moment ago does not bring the banner in, and the answer just given adds no row to "This is what we understood" (the choice that was tapped shows as chosen).
   - The line "Opening your plan…" and the block beside a spoken question have their place from the start. That block is the same height while listening, while the words are written down and while it waits, so the choices under it do not move.
6. **Focus and scroll.**
   - From the box to the questions is a new screen on a phone: the page scrolls so the questions start at the top, and focus goes to the question's heading.
   - When a question follows another and the page was scrolled past "This is what we understood" (the state box goes to the top when it is tapped on a phone, 2.12), the page scrolls back so that block and the new question are both in view.
   - After a move to `/plan` inside the site, focus goes to the plan's heading. After "Change" it goes to "This is what we understood". A heading focused by script shows no ring.
   - Going back to the plan restores the scroll position, because the plan is drawn in full at once from memory.

**On "static first, then load the rest in the background".** The owner asked for this to be judged, not obeyed.

- It is already how the site is built: every page is a static file, and in a production build the browser fetches the other pages in the background after the first one is shown. Much of the reload feel on header links exists only under `next dev`.
- It is the right order. Nothing heavy sits in the main path.
- Applied plainly, it is not a cure and would add to the fault: the jitter came from content arriving late into space nobody had kept, which is what "load it later" produces. More static HTML cannot help `/plan` either, because the plan depends on what is saved on the device.
- What was built instead: client moves only, the next screen prepared while the current one is still in use, drawn from memory at once and refreshed behind, and space kept for whatever does arrive late.

**Measured after the change** (headless Chrome, 360 by 740, `next dev`, the three walks in the scratchpad):

| Step | Before | After |
|---|---|---|
| Last answer to plan | 4 screens, footer in view twice, shift 1.0 | 1 change: the held screen, then the plan. Shift counted by the metric 0.001 to 0.009 |
| "Change" on the plan | full page load, the empty start screen for 0.2 to 2 s | client move, straight to the three facts, shift 0 |
| "Continue" | "Opening…" then skeleton then plan | the plan |
| Back to the plan from a step's page | skeleton, scroll lost | the plan, scroll restored |
| Cold load of `/plan`, `/schemes`, home with a saved plan | CLS 0.476, 0.054, 0.142 | under 0.02 each |
| Language menu on the plan | full page load, product lost from a shared address | client move, address kept |

Not done, on purpose:

- A cross-fade between pages. `ViewTransition` needs an experimental Next.js setting, and a fade should be judged on a production build once the screens no longer jump.
- `Access-Control-Max-Age` on the API. It is a server change, worth one request per plan, and only where site and API are on different addresses.
- Keeping the full plan answer in storage between visits. A page opened cold shows the static page, then the plan after one request.
- Skipping the match lookup for a sentence of more than three words (the diagnosis suggested it). The list no longer moves anything, and a person who types a four-word product name should still get matches to tap instead of a paid sentence reading.

---

## 3. TypeScript types

### 3.1 `web/lib/profile.ts` (profile v2)

Stored in `localStorage` under the key `ineuro:profile` (`KEYS.profile` in `web/lib/paths.ts`). The public site shares its address, and so its storage, with another site, so every key of ours carries the prefix `ineuro:`. A profile saved under the old plain key `profile` is copied across unchanged the first time it is read, and only where the site has the address to itself (no base path).

```ts
export type Stage = "exporting" | "not_exporting" | "no_business";
export type IecAnswer = "none" | "active" | "problem";

export interface SavedProduct {
  /** A product name from the catalogue or from the intake answer. At most 80 characters. Never the text the visitor typed. */
  name: string;
  /** Six digits. */
  hs6: string;
  /** Eight-digit Indian tariff item, when one line was settled on. Starts with hs6. */
  code?: string;
}

export interface ProfileV2 {
  v: 2;
  stage?: Stage;
  /** Two-letter code from STATES. Absent when skipped or never asked. */
  state?: string;
  /** At most 3. */
  products: SavedProduct[];
  iec?: IecAnswer;
  /** The day the IEC was last looked up, YYYY-MM-DD. */
  checked?: string;
  /** Action id -> the day it was ticked, YYYY-MM-DD. */
  done: Record<string, string>;
  /** The last plan the server returned for this stage, state and products. */
  plan?: { asOf: string; actions: string[] };
}

/** The keys the flow machine owns. `iec` and `checked` belong to IecCheck. */
export type Saved = Pick<ProfileV2, "stage" | "state" | "products" | "done" | "plan">;

export const EMPTY: ProfileV2 = { v: 2, products: [], done: {} };

/** Pure. Turns whatever is stored into a valid ProfileV2. Never throws. */
export function migrate(raw: unknown): ProfileV2;

export function readProfile(): ProfileV2;                    // migrate(JSON.parse(stored("profile"))): the key "ineuro:profile"
export function setProfile(change: Partial<ProfileV2>): void; // shallow merge, as today; always writes v: 2
export function useProfile(): ProfileV2;                      // as today
```

`migrate` rules:

- A v1 object `{exporting, iec, checked}` becomes `{v: 2, stage, products: [], done: {}, iec, checked}`. `exporting: "yes"` gives `stage: "exporting"`, `"no"` gives `"not_exporting"`, anything else gives no stage.
- A v2 object is cleaned: unknown stage or state dropped; products kept only with a six-digit `hs6` and a name of at most 80 characters, first 3; `code` kept only if it has eight digits and starts with `hs6`; `done` kept only for ids matching `^[a-z0-9-]+$` with a date value; `plan` kept only with a date and at most 6 ids.
- Anything else becomes `EMPTY`.
- The migration is silent. The stored value is rewritten in v2 form at the next write.

**What may be stored.** The profile never holds a PAN, an IEC number, a firm name, or anything the visitor typed or said.

- From a typed pick, `name` is the official six-digit name from the lookup, cleaned as `TariffSearch` cleans it.
- From an intake answer, `name` is the product name the server returned.
- `readIntake` passes every name through `safeName`: cut to 80 characters, and replaced by `""` if it contains a PAN or IEC pattern (`[A-Z]{5}[0-9]{4}[A-Z]`, case ignored, or ten digits in a row). An empty name is filled from the server's product name at `PLAN_OK`.

`IecCheck` changes with the profile: it shows its prompt when `stage === "exporting"` or `iec` is set, and its `says` prop sets `stage` only when no stage is stored.

### 3.2 `web/lib/flow.ts`

```ts
import type { Saved, SavedProduct, Stage } from "./profile";   // types only

export type At =
  | "boot" | "start" | "sending" | "asking" | "to_plan"
  | "listening" | "transcribing" | "unheard" | "mic_off"   // the microphone, on top of start or asking
  | "plan_empty" | "plan_loading" | "plan_ready" | "plan_error" | "plan_hold";
export type Page = "home" | "plan";
/** Whose allowance for the paid routes is used up (the API's 402: docs/DEPLOY.md). */
export type Spent = "visitor" | "address" | "site";
export type Problem = "too_short" | "not_business" | "no_product" | "intake_down" | "not_heard" | "not_matched" | "voice_down" | "mic_off" | `spent_${Spent}`;
/** What a spoken answer can answer. The unclear-product choice and the last check are only ever tapped. */
export type Ask = "product" | "state" | "exports";
/** One thing heard, with the question it answered. Memory only. Never stored. */
export interface Turn { asked: Ask; heard: string; ok: boolean }

/** One answer to "Which is closest to your <thing>?". */
export interface Choice {
  hs6: string;
  code?: string;   // set when the choice is a single tariff line
  label: string;   // tariff wording, shown as the choice
  under: string;   // the group it sits in, shown smaller
}
/** A product whose candidate lines differ at six digits. 2 to 4 choices. */
export interface Pending { name: string; choices: Choice[] }

export interface Draft {
  stage?: Stage;
  state?: string;
  stateAnswered: boolean;   // a state was chosen, or "Skip" was tapped
  products: SavedProduct[];
  pending: Pending[];
}

export interface IntakeFacts {
  isBusiness: boolean;
  products: SavedProduct[];
  pending: Pending[];
  state?: string;      // only a code in STATES
  exports?: boolean;   // undefined when the answer says "unknown"
}

export interface PlanSummary {
  asOf: string;
  actions: string[];
  names: Record<string, string>;   // hs6 -> product name
}

export interface Query { code?: string; stage?: string; state?: string; change?: string; done?: string }

export interface Context {
  lang: string;
  page: Page;
  saved: Saved;
  draft: Draft;
  text: string;
  spokenIn: string;
  problem: Problem | null;
  shared: boolean;
  theirs: string[];
  loaded: PlanSummary | null;
  voice: boolean;
  auto: boolean;
  editing: "state" | "exports" | null;
  turns: Turn[];
  unchecked: boolean;
}
export interface Flow { at: At; ctx: Context }

export type Event =
  | { type: "INIT"; page: Page; lang: string; saved: Saved; query: Query; on: string; unchecked?: boolean }
  | { type: "PICK"; product: SavedProduct }
  | { type: "SEND"; text: string; spokenIn?: string }
  | { type: "INTAKE_OK"; facts: IntakeFacts }
  | { type: "INTAKE_FAIL"; spent?: Spent }
  | { type: "NO_BUSINESS" }
  | { type: "CHOOSE"; choice: number | null }
  | { type: "SET_STATE"; state: string }
  | { type: "SKIP_STATE" }
  | { type: "SET_EXPORTS"; exports: boolean }
  | { type: "GO" }
  | { type: "BACK" }
  | { type: "CONTINUE" }
  | { type: "START_AGAIN" }
  | { type: "PLAN_OK"; plan: PlanSummary }
  | { type: "PLAN_FAIL"; reason: "bad" | "down" }
  | { type: "RETRY" }
  | { type: "TICK"; id: string; done: boolean; on: string }
  | { type: "ADOPT"; on: string }
  | { type: "MIC" }
  | { type: "MIC_OFF" }
  | { type: "QUIET" }
  | { type: "CLIP" }
  | { type: "HEARD"; text: string; spokenIn: string }
  | { type: "VOICE_FAIL"; spent?: Spent }
  | { type: "CLOSE" }
  | { type: "EDIT"; question: "state" | "exports" | null };

export type GuardName =
  | "always" | "onHome" | "onPlan" | "wantsChange" | "noSubject" | "noBusiness" | "canSend"
  | "hasSaved" | "notBusiness" | "factsEmpty" | "canChoose" | "leavesNone" | "completes"
  | "complete" | "validState" | "asksExports" | "bad" | "own" | "shared"
  | "answering" | "mustAsk" | "silent" | "canSpeak" | "canEdit" | "saidNothing" | "hearsState" | "hearsExports" | "leavesOpen";

/** One row of the table in docs/FLOW.md. `guard` is GuardName values joined by " & ". */
export interface Rule { id: number; from: At; on: Event["type"]; guard: string; to: At }
export const TRANSITIONS: readonly Rule[];
export const GUARDS: Record<GuardName, (ctx: Context, event: Event) => boolean>;

export type Effect =
  | { type: "intake"; body: IntakeRequest }
  | { type: "plan"; body: PlanRequest }
  | { type: "goto"; path: string }                                  // path after "/{lang}/": "plan/"
  | { type: "listen"; ask: Ask; auto: boolean; maxMs: number }      // open the microphone for one answer
  | { type: "voice" };                                              // send the audio just recorded to /v1/intake/voice

export const initial: Flow;   // { at: "boot", ctx: empty }
export function transition(flow: Flow, event: Event): Flow;
export function effect(flow: Flow): Effect | null;

export function asks(ctx: Pick<Context, "draft" | "editing">): Ask | "closest" | "confirm";
export function answering(draft: Draft): boolean;
export function prepares(flow: Flow): PlanRequest[];
export function savedRequest(saved: Saved, lang: string): PlanRequest | null;
export function complete(draft: Draft): boolean;
export function hasSubject(saved: Saved): boolean;
export function progress(saved: Saved): { done: number; total: number } | null;
export function readIntake(res: IntakeResponse): IntakeFacts;
export function planRequest(ctx: Context): PlanRequest;
export function ticked(saved: Saved): string[];
export function shareQuery(draft: Draft, done?: string[]): string;
export function parseDone(query: Query): string[];
export function parseQuery(query: Query): Draft | null;
export function safeName(name: string): string;

/** The 36 codes the server knows (server/internal/intake stateCodes). */
export const STATES = ["AN","AP","AR","AS","BR","CH","CG","DH","DL","GA","GJ","HR","HP","JK","JH","KA","KL","LA","LD","MP","MH","MN","ML","MZ","NL","OD","PY","PB","RJ","SK","TN","TS","TR","UP","UK","WB"] as const;
/** The eight suggested in the state box while it is empty, in this order. */
export const COMMON_STATES = ["MH","GJ","TN","KA","UP","DL","WB","RJ"] as const;
export const MAX_PRODUCTS = 3;

// Wire types, mirrored from section 4.
export interface IntakeRequest { text: string; language: string; reply: "en"; owner_language: ""; asked: ""; history: [] }
export interface IntakeResponse {
  is_business: boolean;
  state: string;                               // "" or a code
  exports_already: "yes" | "no" | "unknown";
  products?: { name: string; kind: "own" | "related"; lines: { code: string; description: string; group: string }[] }[];
}
export interface PlanRequest { stage: Stage; codes: string[]; state: string; lang: string }
```

`readIntake` rules:

- Only products with `kind: "own"` and at least one line are used. `related` products are ignored. At most `MAX_PRODUCTS`, in the order given.
- Lines are grouped by their first six digits, in the order given.
- One group: the product is settled. `{name, hs6, code}` with `code` set only if the group has one line.
- Two or more groups: the product is pending, with one choice per group, the first four.
- A choice from a one-line group: `label` is the line's `description`, `under` is the last part of its `group` (after the last ` > `), `code` is set.
- A choice from a group of several lines: `label` is the last part of the first line's `group`, `under` is the first part, no `code`.
- `state` is kept only if it is in `STATES`. `exports` is `true` for `"yes"`, `false` for `"no"`, otherwise undefined.

Settling a pending product (`CHOOSE` with an index) adds `{name, hs6, code}` from the choice to `draft.products`.

`web/lib/hear.ts` exports the pure readers of 2.11: `hearState(text, spokenIn?)`, `hearYesNo(text, spokenIn?)`, `statesIn(text)`, `filterStates(typed, name)`, and the keys they are built on (`roman`, `plain`, `firm`, `loose`). `web/lib/recorder.ts` exports `take(opts, ends)`, one recording with exactly one ending. `web/lib/planCache.ts` exports `fetchPlan`, `peek`, `warm`, `whenIdle` and the in-memory `visit` flags.

### 3.3 `web/lib/planApi.ts`

```ts
export type Outcome = "free_now" | "staged" | "partial" | "quota" | "excluded" | "already_zero" | "no_line";

export interface Insight {
  id: string;     // "<deal>:<hs6>"
  deal: string;   // "eu"
  hs6: string;
  market: { from_all: number; from_india: number; share_pct: number; year: number; currency: "EUR"; read_on: string } | null;
  duty: {
    outcome: Outcome;
    listed_min: number | null;
    listed_max: number | null;
    listed_text: string;
    free_year: number;
    lines: number;
    day_one: number;
    some_other: boolean;
  };
}

export interface PlanResponse {
  as_of: string;
  deal: { id: string; title: string; status: "in_force" | "signed"; since: string; checked: string };
  products: { code: string; hs6: string; name: string; heading: string }[];
  insights: Insight[];
  actions: { id: string; scheme?: string; ends_on?: string }[];
  schemes: { slug: string; status: "active" | "expiring" | "expired" | "announced"; valid_to: string | null; for_product: boolean }[];
  help: { name: string; phone: string; email: string; schemes: string[] }[];
  caveats: string[];
  licences: { id: string; need: "law" | "benefits" | "buyer" | "policy"; hs6: string[]; some?: string[] }[];
  // The reconciled position of each product that has one (catalog.export_position, docs/SCHEMA.md). The page reads this
  // for its box, its "Prepare your product" line and its "no licence of its own" sentence. `notices` and the policy rows
  // of `licences` stay for pages built before it.
  export: { hs6: string; status: "" | "free" | "free_with_conditions" | "restricted" | "prohibited" | "varies";
            facts: ExportFact[]; pending: ExportFact[] }[];
  // says, status: what the notice decided, where it has been read by hand (catalog.notice_note). Absent: only the title is known
  notices: { number: string; date: string; title: string; url: string; hs6: string[]; says?: string; status?: "free" | "free_with_conditions" | "restricted" | "prohibited" | "mixed" | "other" }[];
}
```

### 3.4 Tests without a new dependency

`bun test` runs `web/lib/flow.test.ts`, `voice.test.ts` and `hear.test.ts` with bun's own runner. `tsc` must still pass, so WEB adds `web/lib/bun-test.d.ts` with a small `declare module "bun:test"` (`describe`, `test`, `expect`) and `interface ImportMeta { dir: string }`. Add `"test": "bun test"` to `web/package.json` scripts. No package is added.

---

## 4. Server API

All three changes are additive. Errors are plain text with a status code, as everywhere else in this API. The web switches on the status only.

### 4.1 `POST /v1/plan`

- No model call and no call to the language service. The handler's package must not import `sarvam`.
- Rate limit: 60 a minute per address (`rateLimit(60, time.Minute)`).
- Body limit 4 KB. Time limit 10 s. `Cache-Control: no-store` (the default).
- The deal is `eu`, the only one with a loaded schedule.

**Request**

```json
{ "stage": "not_exporting", "codes": ["610910"], "state": "TN", "lang": "en" }
```

| Field | Rule |
|---|---|
| `stage` | `exporting`, `not_exporting` or `no_business` |
| `codes` | 0 to 6 strings of 6 or 8 digits. At least one unless the stage is `no_business`, where the list is ignored |
| `state` | `""` or one of the 36 two-letter codes |
| `lang` | A site language code. Accepted and not used in slice 1: nothing in the answer is prose. An unknown value is treated as `en` |

**Errors**

| Status | Body | When |
|---|---|---|
| 400 | `bad request` | Not JSON, or larger than 4 KB |
| 400 | `bad stage` | Unknown stage |
| 400 | `bad codes` | A code that is not 6 or 8 digits, more than 6 codes, or none when one is needed |
| 400 | `bad state` | Not empty and not a known code |
| 429 | `too many requests` | Over the rate limit |
| 503 | `unavailable` | The database could not be read |

A well-formed code that is in no table is not an error. Its insight has outcome `no_line`.

**Response fields**

| Field | Built from |
|---|---|
| `as_of` | The deal's `checked` date as `YYYY-MM-DD` (parsed with the layout `2 Jan 2006`). If it cannot be parsed, the newest `loaded_on` in `catalog.deal_trade` for the deal |
| `deal` | `catalog.deal` content for `eu`: `id` (slug), `title`, `status`, `since`, `checked`, as stored |
| `products` | One per distinct six-digit code, in request order. `code` is the first code sent for it. `name` is `catalog.hs_heading` for the six digits, `heading` for the first four. `""` when unknown |
| `insights` | One per product, same order. See section 6 |
| `actions` | The first three actions of the stage that apply. See section 5 |
| `schemes` | `intake.ChooseSchemes` over the schemes that are current (below), with the facts below. At most 6, in its order |
| `help` | The contacts of `schemes`, in that order, one entry per distinct phone and email pair, first 3. `schemes` lists the slugs that share the contact. `name` is the first one's |
| `caveats` | Ids for "The catch", chosen from the first insight. See 6.3 |
| `licences` | What the products need before export, beyond the IEC: `{id, need, hs6[], some[]?}` (`some`: the products of which the licence is for some kinds only, shown as a note beside it; the row `export-authorisation` is added by the plan itself for products whose export position is Restricted) for each row of the licences catalogue (`catalog/<lang>/licences.json`) whose product codes cover a product of the plan. `need` is `law`, `buyer`, `benefits` or `policy`. Wording comes from the catalogue file |
| `notices` | At most five DGFT notices from the last 12 months about the export policy of the plan's products, newest first: `{number, date, title, url, hs6[]}`, title as published |

Arrays are never `null`. `scheme` and `ends_on` are left out when empty.

**Facts given to `ChooseSchemes`**

- `Sells`: `"goods"` when there is a code, `"unknown"` otherwise.
- `Exports`: `"yes"` for `exporting`, `"no"` otherwise.
- `State`: the request's state.
- `HasGoods`: there is a code.
- Products: one product of kind `own`, whose lines are every `catalog.product` row whose `hs_code` equals an eight-digit code or starts with a six-digit code, with their scheme links.

**Current schemes.** A scheme is current when `status` is not `expired` and `valid_to` is empty or not before today (Asia/Kolkata). The plan handler drops the others before calling `ChooseSchemes`. `ChooseSchemes` itself is not changed.

**Stage `no_business`.** The answer has `as_of` and `deal`, and every list is empty. The web does not call it in slice 1; the holding screen needs no request.

#### Worked example 1: cotton T-shirts, Tamil Nadu, not exporting

```
POST /v1/plan
{"stage":"not_exporting","codes":["610910"],"state":"TN","lang":"en"}
```

```json
{
  "as_of": "2026-12-28",
  "deal": { "id": "eu", "title": "India–EU trade deal", "status": "signed", "since": "16 Dec 2026", "checked": "28 Dec 2026" },
  "products": [
    {
      "code": "610910",
      "hs6": "610910",
      "name": "T-shirts, singlets and other vests; of cotton, knitted or crocheted",
      "heading": "T-shirts, singlets and other vests; knitted or crocheted"
    }
  ],
  "insights": [
    {
      "id": "eu:610910",
      "deal": "eu",
      "hs6": "610910",
      "market": { "from_all": 7003127686, "from_india": 701184239, "share_pct": 10, "year": 2025, "currency": "EUR", "read_on": "2026-12-28" },
      "duty": { "outcome": "free_now", "listed_min": 12, "listed_max": 12, "listed_text": "12", "free_year": 1, "lines": 1, "day_one": 1, "some_other": false }
    }
  ],
  "actions": [
    { "id": "dgft-account" },
    { "id": "iec-apply" },
    { "id": "eu-deal-read" }
  ],
  "schemes": [
    { "slug": "msme-international-cooperation", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "zed-certification", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "districts-as-export-hubs", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "epm-market-access-support", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "rosctl", "status": "expiring", "valid_to": "2026-12-31", "for_product": true },
    { "slug": "trace", "status": "active", "valid_to": null, "for_product": false }
  ],
  "help": [
    { "name": "IC Section, Ministry of MSME (Shri Hemant Sharma, Section Officer, IC)", "phone": "011-23063526", "email": "ic.sec-msme@gov.in", "schemes": ["msme-international-cooperation"] },
    { "name": "ZED team, Quality Council of India (Mr. Shivam Chaubey), Monday to Friday 9:00 AM to 5:30 PM", "phone": "9773770346", "email": "zed@qcin.org", "schemes": ["zed-certification"] },
    { "name": "DGFT Headquarters helpdesk, Vanijya Bhawan, 'A' Wing, 16 Akbar Road, New Delhi 110011", "phone": "1800-572-1550", "email": "dgftedi@nic.in", "schemes": ["districts-as-export-hubs"] }
  ],
  "caveats": ["not_in_force", "normal_rate", "rivals_zero", "not_an_order"]
}
```

Where the figures come from: one EU line, `61091000` "Of cotton", listed rate 12, category A, `free_now`. Trade for 2025: 7,003,127,686 euros from all suppliers, 701,184,239 from India (10.0%), loaded on 28 Dec 2026. The Indian line `61091000` is linked to `rosctl` only, so `rodtep` (shown only when linked) is left out.

What the page says with these facts:

> **The EU buys €7 billion of this a year. 10% comes from India.**
> The EU's normal duty on it is 12%. Under the India–EU deal, it goes to zero on the day the deal starts.
> *EU imports from outside the EU, 2025. Figures read on 28 Dec 2026. Source: Eurostat, dataset DS-045409. Totals by product group are our own sums; Eurostat is not responsible for them.*

#### Worked example 2: shrimp, Andhra Pradesh, exporting

```
POST /v1/plan
{"stage":"exporting","codes":["030617"],"state":"AP","lang":"en"}
```

```json
{
  "as_of": "2026-12-28",
  "deal": { "id": "eu", "title": "India–EU trade deal", "status": "signed", "since": "16 Dec 2026", "checked": "28 Dec 2026" },
  "products": [
    {
      "code": "030617",
      "hs6": "030617",
      "name": "Crustaceans; frozen, shrimps and prawns, excluding cold-water varieties, in shell or not, smoked, cooked or not before or during smoking; in shell, cooked by steaming or by boiling in water",
      "heading": "Crustaceans; in shell or not, live, fresh, chilled, frozen, dried, salted or in brine; smoked, cooked or not before or during smoking; in shell, steamed or boiled, whether or not chilled, frozen, dried, salted or in brine"
    }
  ],
  "insights": [
    {
      "id": "eu:030617",
      "deal": "eu",
      "hs6": "030617",
      "market": { "from_all": 3389849898, "from_india": 601892791, "share_pct": 17.8, "year": 2025, "currency": "EUR", "read_on": "2026-12-28" },
      "duty": { "outcome": "staged", "listed_min": 12, "listed_max": 12, "listed_text": "12", "free_year": 6, "lines": 5, "day_one": 3, "some_other": false }
    }
  ],
  "actions": [
    { "id": "refund-rate", "scheme": "rodtep", "ends_on": "2026-12-31" },
    { "id": "trade-connect" },
    { "id": "origin-proof" }
  ],
  "schemes": [
    { "slug": "rodtep", "status": "expiring", "valid_to": "2026-12-31", "for_product": true },
    { "slug": "duty-drawback", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "epm-interest-subvention", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "ecgc-small-exporters-policy", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "trace", "status": "active", "valid_to": null, "for_product": false },
    { "slug": "epm-collateral-support", "status": "active", "valid_to": null, "for_product": false }
  ],
  "help": [
    { "name": "ICEGATE Helpdesk, Directorate General of Systems and Data Management, CBIC (shipping bill claims and e-scrips; 24x7)", "phone": "1800-3010-1000", "email": "icegatehelpdesk@icegate.gov.in", "schemes": ["rodtep", "duty-drawback"] },
    { "name": "DGFT Helpdesk and Export Promotion Mission section, DGFT Headquarters, Vanijya Bhawan, New Delhi", "phone": "1800-111-550", "email": "epm-dgft@gov.in", "schemes": ["epm-interest-subvention", "epm-collateral-support"] },
    { "name": "ECGC Limited, Registered Office, ECGC Bhawan, M.V. Road, Andheri East, Mumbai 400069 (Monday to Friday, 9:30 AM to 5:30 PM)", "phone": "1800-22-4500", "email": "contact@ecgc.in", "schemes": ["ecgc-small-exporters-policy"] }
  ],
  "caveats": ["not_in_force", "normal_rate", "rivals_zero", "not_an_order"]
}
```

Where the figures come from: five EU lines under `030617`, all listed at 12. Three are `free_now` (`03061791`, `03061793`, `03061794`). Two are `staged`: `03061792` to zero in year 4 and `03061799` in year 6. Trade for 2025: 3,389,849,898 euros from all suppliers, 601,892,791 from India (17.8%). All seven Indian lines under `030617` carry a RoDTEP rate, so `rodtep` is shown for the product and `rosctl` is not. On and after 1 Jan 2027, unless the seed's end dates change, `rodtep` drops out of `schemes` and the steps become `trade-connect`, `origin-proof`, `trade-fairs`.

What the page says with these facts:

> **The EU buys €3.4 billion of this a year. 17.8% comes from India.**
> The EU's normal duty on it is 12%. Under the India–EU deal, it falls in equal yearly steps and reaches zero in year 6 of the deal. Some kinds reach zero on the first day.

### 4.2 `POST /v1/intake`: two more fields

The answer gains two fields. Both are already read out of the single existing model call. There is no second call and **no change to the prompt or the schema** in slice 1.

```json
{ "is_business": true, "state": "TN", "exports_already": "no", "journey": "explore" }
```

Every other field of the answer stays as it is today.

| Field | Value |
|---|---|
| `state` | `StateCode(m.State)` when that is one of the 36 codes, otherwise `""` |
| `exports_already` | `yes`, `no` or `unknown`, as the model returned it. Any other value becomes `unknown` |

Both are set whether or not `is_business` is true. `journey` stays for the old component.
The mock tests cover them: a stand-in answer with state "Tamil Nadu" and exports "no" gives `"TN"` and `"no"`; an unrecognised place gives `""`.

### 4.3 `GET /v1/deals/{deal}/lookup`: the `words=1` switch

`GET /v1/deals/eu/lookup?q=cotton+t-shirts&words=1`

With `words=1` the handler passes no embedding function to `catalog.DealLookup`, whether or not a language-service key is set. The paid meaning-search can then never run, and `by` is never `meaning`. Without the switch the route behaves as today. The answer's shape does not change. The home picker always sends `words=1`.

Answers read from the test build today (no key):

| `q` | `by` | First products |
|---|---|---|
| `cotton t-shirts` | `name` | `610910`, `610990` |
| `shrimp` | `words` | `160521`, `160529`, `030617`, … |
| `towels` | `name` | `630260`, `630492`, … |
| `610910` | `code` | `610910` |
| `software services` | `any_word` | loose matches |

---

## 5. Actions catalogue

### 5.1 Format: `data/seed/actions.yaml`

```yaml
# The steps a plan can show under "Your next steps". Loaded by `make seed`, published by `make export`.
# Voice: the reader is a small-business owner. Short sentences. State facts. No remarks about our own work. Never the word "free".
# id:        lower-case letters, digits and dashes. Never rename or reuse an id: ticks on people's devices are stored under it.
# stages:    who sees it: not_exporting, exporting, or both. Within a stage, the order in this file is the order shown.
# scheme:    optional scheme slug. The step is shown only while that scheme is current and fits the business
#            (the rules in matching.yaml, without the limit of six). The scheme's end date, if it has one, is shown with the step.
# link.href: ONE page inside the site, without the language prefix. `make seed` fails if that guide, scheme or deal does not exist.
# A plan shows the first three steps of the stage that apply, so each stage needs at least three steps without `scheme`.
actions:
  - id: dgft-account
    stages: [not_exporting]
    title: Create your DGFT account
    text: One account on the DGFT website is the starting point for everything else. No documents are needed.
    link: { label: Show me how, href: guides/dgft-account }
  # … the rest of 5.2
```

`make seed` refuses the file when: an id repeats or is not `^[a-z0-9-]+$`; `stages` is empty or names another stage; `title`, `text` or `link` is missing; `link.href` does not match `^[a-z0-9-]+(/[a-z0-9-]+)*$`; a `guides/<slug>`, `schemes/<slug>…` or `deals/<slug>…` target does not exist in the seed files; `scheme` names an unknown scheme; a stage has fewer than three actions without `scheme`.

Storage: `catalog.action (id text primary key, position int not null, content jsonb not null)`, in a new migration `server/db/migrations/0016_actions.sql`, with `GRANT SELECT … TO role_api` as migration 0015 does. The table is emptied and refilled by each seed, as guides and journeys are.

### 5.2 The initial list

Built from the two journeys and the four guides in `data/seed/guides.yaml`. Every link was opened on the running site on 29 Dec 2026 and answered 200.

| # | id | Stage | Shown when | Title | Text | Link label | `href` |
|---|---|---|---|---|---|---|---|
| 1 | `dgft-account` | not_exporting | always | Create your DGFT account | One account on the DGFT website is the starting point for everything else. No documents are needed. | Show me how | `guides/dgft-account` |
| 2 | `iec-apply` | not_exporting | always | Get your export number (IEC) | Every exporter needs this number. You apply for it from inside the DGFT account. The fee is Rs 500. | How to apply for the IEC | `guides/iec-application` |
| 3 | `eu-deal-read` | not_exporting | always | Read what the EU deal means for your goods | The deal is signed but has not started. See what your goods face in the EU today, and what to set up before it starts. | The India–EU trade deal | `deals/eu` |
| 4 | `refund-garments` | exporting | scheme `rosctl` | Check the tax refund for garments and made-ups | Your product is in the group this refund covers (RoSCTL). See the conditions and how it is claimed. | See the RoSCTL scheme | `schemes/rosctl` |
| 5 | `refund-rate` | exporting | scheme `rodtep` | Check the refund rate on your product | Look up your product code and see the RoDTEP refund rate and any cap. | Check my product codes | `schemes/rodtep/list` |
| 6 | `trade-connect` | exporting | always | Make sure your Trade Connect login works and your IEC is linked | Newer support, including trade fair help, is applied for on Trade Connect. Your DGFT login works there. | Show me how | `guides/trade-connect-account` |
| 7 | `origin-proof` | exporting | always | Learn how your buyer claims the lower duty | The lower duty is not automatic. Your buyer claims it with a certificate of origin from you. The steps are the same for every deal. | See the steps | `deals/claim-lower-duty` |
| 8 | `trade-fairs` | exporting | always | Take part in trade fairs with government support | You join through your export council. Membership must be at least three months old before the event. | How trade fair support works | `schemes/epm-market-access-support` |

What each kind of business gets today:

| Business | Steps |
|---|---|
| Not exporting, any product | `dgft-account`, `iec-apply`, `eu-deal-read` |
| Exporting, garments (linked to RoSCTL) | `refund-garments`, `trade-connect`, `origin-proof` |
| Exporting, a product with a RoDTEP rate | `refund-rate`, `trade-connect`, `origin-proof` |
| Exporting, neither refund fits or both have ended | `trade-connect`, `origin-proof`, `trade-fairs` |
| No business yet | none |

### 5.3 How the server picks

For the request's stage, walk the actions in file order and keep the first three that apply.
An action with `scheme` applies only when that scheme is current (4.1) and `ChooseSchemes` would list it for this business if its list had no limit of six. Such an action is returned with `scheme` and, when the scheme has a `valid_to`, `ends_on`.
The API returns ids only. It never returns action text.

### 5.4 How action text reaches the web, per language

It follows the route schemes and guides take today.

1. `make seed` loads `actions.yaml` into `catalog.action`.
2. `make export` writes `web/public/catalog/en/actions.json` (7.1).
3. `actions.json` is added to `catalogueFiles` in `server/internal/ingest/translate.go`, and not to `coreFiles`. Its prose (`title`, `text`, `link.label`) is then picked up by `make translate-catalog` whenever the owner runs it. Nobody runs it in slice 1.
4. Until a language has it translated, the export leaves that language without an `actions.json`. That is the existing rule for a file added later, and it does not take the language's other files down.
5. `web/lib/catalog.ts` gains `getActions(lang)`, which reads `public/catalog/<lang>/actions.json` and falls back to `en`, as `getGuides` does. A missing file gives `[]`.
6. `app/[lang]/plan/page.tsx` reads the actions at build time and hands them to the client component. The browser joins them to the ids in the `/v1/plan` answer. An id the page does not know is skipped.

So in slice 1 every language shows the steps in English, and nothing breaks.

---

## 6. Insight facts, sentences and caveats

### 6.1 Facts (server)

One insight per product. The server sends numbers and ids only. Sentences are built in the web from the dictionary. No model writes any of this.

**`market`**: the newest year in `catalog.deal_trade` for the deal and the six digits. `share_pct` is `100 × from_india / from_all`, rounded to one decimal. `read_on` is `loaded_on`. `market` is `null` when there is no row or `from_all` is 0.

**`duty`**: read from every `catalog.deal_tariff` line of the deal under the six digits. This needs one new query; `DealGainFor` cannot be used alone because it returns nothing when no line falls to zero.

Count the lines by kind:

| Kind | Lines counted |
|---|---|
| `day_one` | `outcome = 'free_now'` and `base_pct` is not 0 (a null rate counts) |
| already | `outcome = 'free_now'` and `base_pct = 0` |
| staged | `outcome = 'staged'` |
| partial, quota, excluded | by `outcome` |

Then choose the outcome, first match wins:

| Outcome | When | Lines that decide it |
|---|---|---|
| `no_line` | no line at all | none |
| `staged` | `day_one + staged > 0` and `staged > 0` | the `day_one` and staged lines |
| `free_now` | `day_one > 0` | the `day_one` lines |
| `partial` | any partial line | the partial lines |
| `quota` | any quota line | the quota lines |
| `excluded` | any excluded line | the excluded lines |
| `already_zero` | otherwise (every line is already at zero) | none |

| Field | Meaning |
|---|---|
| `lines` | All lines under the six digits |
| `day_one` | The `day_one` count above |
| `free_year` | For `free_now` and `staged`: the largest `free_year` among the deciding lines. Otherwise 0 |
| `some_other` | For `free_now` and `staged`: there is also a partial, quota or excluded line. Otherwise false |
| `listed_min`, `listed_max` | Smallest and largest `base_pct` among the deciding lines, only when every one of them has a plain percentage. Otherwise both `null` |
| `listed_text` | `base_rate` as printed, only when every deciding line prints the same one. Otherwise `""` |

Checked against the database today: `610910` free_now 12–12 year 1; `030617` staged 12–12 year 6, `day_one` 3 of 5; `640399` free_now 5–8; `091030` already_zero; `100630` excluded; `720839` quota; `040690` staged with `some_other`; `220421` staged with no percentage.

### 6.2 Sentences (web, English, in `web/dictionaries/en.ts` under `plan.insight`)

Placeholders are lower-case letters in braces, as `scripts/translate-ui.ts` expects.

**Headline**

| Key | When | Text |
|---|---|---|
| `headline` | `market` and `from_india` ≥ 1,000,000 | The EU buys {all} of this a year. {share} comes from India. |
| `headlineLow` | `market` and `from_india` < 1,000,000 | The EU buys {all} of this a year. Almost none comes from India. |
| `headlineNone` | `market` is `null` | We have no trade figures for this product. |

`{all}` is `euros(from_all)` from `lib/money.ts` ("€7 billion"). `{share}` is `share_pct` with at most one decimal and a percent sign ("10%", "17.8%"). The two numbers are set in bold.

**The listed duty** (left out for `already_zero` and `no_line`)

| Key | When | Text |
|---|---|---|
| `listed` | `listed_min` is set, or else `listed_text` is not empty | The EU's normal duty on it is {duty}. |
| `listedVaries` | neither | The EU's normal duty on it depends on the exact kind. |

`{duty}` is `dutyRange(listed_min, listed_max)` ("12%", "5–8%"), or `listed_text` as printed ("32 EUR/hl").

**What the deal does**

| Key (outcome) | Text |
|---|---|
| `free_now` | Under the India–EU deal, it goes to zero on the day the deal starts. |
| `staged` | Under the India–EU deal, it falls in equal yearly steps and reaches zero in year {n} of the deal. |
| `partial` | Under the India–EU deal, it is cut, but not to zero. |
| `quota` | Under the India–EU deal, a lower duty applies only to a limited quantity each year. |
| `excluded` | The India–EU deal leaves this product out, so the duty does not change. |
| `already_zero` | The EU already charges no duty on this. The India–EU deal changes nothing for it. |
| `no_line` | We could not find this product in the deal's duty list, so we cannot say what the deal changes. |

**Added after it**

| Key | When | Text |
|---|---|---|
| `someDayOne` | `staged` and `day_one > 0` | Some kinds reach zero on the first day. |
| `someOther` | `some_other` | Some kinds of this product get a smaller cut or none. |

**Caption**

`caption`: "EU imports from outside the EU, {year}. Figures read on {date}." Then the credit line and link from `getDealTariff("eu").trade` (read at build time, as the gains page does). No caption when `market` is `null`.

Only the first insight is shown in part 2. Insights for other products go under "More" in the same form.

### 6.3 Caveats ("The catch")

The server chooses the ids from the first insight. The web shows them in the order sent and skips an id it does not know.

| Outcome of the first insight | Ids, in order |
|---|---|
| `free_now`, `staged`, `partial`, `quota` | `not_in_force` (only while the deal's status is `signed`), `normal_rate`, `rivals_zero`, `not_an_order` |
| `excluded`, `already_zero`, `no_line` | `figures_only` |
| no insight | none |

| Id | Text (`plan.caveat`) |
|---|---|
| `not_in_force` | The India–EU deal is signed but has not started. Nothing changes today. |
| `normal_rate` | The duty shown is the EU's normal rate. Indian goods may pay a lower rate today, so the change can be smaller than it looks. |
| `rivals_zero` | Sellers from some other countries may already pay no duty on this in the EU. The deal may only bring India level with them. |
| `not_an_order` | A lower duty is not an order. You still need a buyer. |
| `figures_only` | These figures show what the EU buys. They do not promise an order or a profit. |

### 6.4 The other new wording

WEB adds two top-level keys to `en.ts`: `intake` and `plan`. Other languages fall back to English through `over()` in `lib/i18n.ts`. `make translate` is not run.
Rules for any string added later: plain words, short sentences, never "free", no saving amount, no claim that India will be ahead of rivals, no reason given for a price gap, no remark about our own work.

```ts
intake: {
  heading: "What do you make or sell?",
  sub: "See what Europe's trade deals change for it, and what to do next.",
  label: "Your product",
  hint: "Type one or two words and pick from the list. Or say it in a sentence and press Send.",
  placeholder: "cotton T-shirts, turmeric powder, leather bags",
  pickTitle: "Pick the closest one",
  loose: "No product matches all of that. These are the closest.",
  noMatch: "Nothing matches that yet. Try one or two plain words, or say it in a sentence and press Send.",
  listDown: "The list is not loading. Check your connection.",
  noBusiness: "I don't have a business yet",
  thinking: "Looking up your product…",
  problem: {
    too_short: "Please type a few letters of what you make or sell.",
    not_business: "Tell us what you make or sell. For example: cotton T-shirts.",
    no_product: "We could not match that to a product. Type one or two words, such as towels, and pick from the list.",
    intake_down: "We cannot read sentences right now. Type one or two words and pick your product from the list.",
  },
  // an allowance for voice and sentence search is used up: who reached it, then what still works
  spent: {
    visitor: "You have reached this browser's limit for voice and sentence search.",
    address: "Voice and sentence search have reached today's limit for your network. They start again tomorrow.",
    site: "Voice and sentence search have reached today's limit for everyone. They start again tomorrow.",
    box: "Type one or two words and pick your product from the list.",
    answer: "Tap your answer below.",
  },
  voice: {
    notHeardAnswer: "We did not hear an answer. Tap the microphone and say it, or tap your answer below.",
    notMatchedState: "We heard “{words}”. We could not find a state in that. Pick your state below, or tap the microphone and say only its name.",
    notMatchedYesNo: "We heard “{words}”. We could not tell if that means yes or no. Tap your answer below.",
    downAnswer: "We cannot write down speech right now. Tap your answer below.",
    downBox: "We cannot write down speech right now. Type what you make or sell.",
    micOffAnswer: "We could not use the microphone. Tap your answer below.",
    answerByVoice: "Answer by voice",
    sayState: "Say only the name of your state, or pick it below.",
    sayYesNo: "Say yes or not yet, or tap your answer below.",
    cancel: "Cancel",
    log: "What we heard",
    youSaid: "You said",
    notUnderstood: "Not understood",
    listenQ: "Listen to the question",
  },
  understood: "This is what we understood",
  change: "Change",
  changeOf: "Change: {answer}",
  keep: "Keep {answer}",
  stateNone: "State not given",
  confirmQ: "Is this right?",
  closest: "Which is closest to your {product}?",
  noneOfThese: "None of these",
  stateQ: "Which state do you work from?",
  stateQNoBusiness: "Which state are you in?",
  statePlaceholder: "Type your state",
  stateOften: "Often picked",
  stateCount: "States found: {n}",
  stateNoMatch: "No state matches “{text}”. Check the spelling, or tap Skip.",
  skip: "Skip",
  exportsQ: "Do you already sell to customers outside India?",
  yes: "Yes",
  notYet: "Not yet",
  go: "Show my plan",
  opening: "Opening your plan…",
  resume: "Your plan: {done} of {total} steps done",
  resumePlain: "Your plan is saved on this device.",
  continue: "Continue",
  startAgain: "Start again",
  states: { AN: "Andaman and Nicobar Islands", AP: "Andhra Pradesh", AR: "Arunachal Pradesh", AS: "Assam", BR: "Bihar", CH: "Chandigarh", CG: "Chhattisgarh", DH: "Dadra and Nagar Haveli and Daman and Diu", DL: "Delhi", GA: "Goa", GJ: "Gujarat", HR: "Haryana", HP: "Himachal Pradesh", JK: "Jammu and Kashmir", JH: "Jharkhand", KA: "Karnataka", KL: "Kerala", LA: "Ladakh", LD: "Lakshadweep", MP: "Madhya Pradesh", MH: "Maharashtra", MN: "Manipur", ML: "Meghalaya", MZ: "Mizoram", NL: "Nagaland", OD: "Odisha", PY: "Puducherry", PB: "Punjab", RJ: "Rajasthan", SK: "Sikkim", TN: "Tamil Nadu", TS: "Telangana", TR: "Tripura", UP: "Uttar Pradesh", UK: "Uttarakhand", WB: "West Bengal" },
},
plan: {
  title: "Your plan",
  bar: "My plan",
  barProgress: "{done} of {total} steps done",
  stage: { exporting: "Already exporting", not_exporting: "Not exporting yet", no_business: "No business yet" },
  change: "Change",
  understood: "This is what we understood",
  understoodFix: "If something is not right, tap Change.",
  loading: "Getting your plan ready…",
  insight: { /* 6.2 */ },
  catchTitle: "The catch",
  caveat: { /* 6.3 */ },
  stepsTitle: "Your next {n} steps",
  endsOn: "Listed to run until {date}.",
  done: "Done",
  helpTitle: "Who can help",
  helpFor: "For: {scheme}",
  moreTitle: "More",
  otherProducts: "Your other products",
  schemesTitle: "Schemes that may fit your business",
  working: "Show the working",
  checked: "Checked on {date}.",
  holdTitle: "Start by seeing what Europe buys from India",
  holdText: "You said you do not have a business yet. A good first look is what Europe already buys from India, and where the duty is set to fall.",
  holdLink: "See which products Europe buys most from India",
  holdCatch: "A product on that list is not a promise of orders or profit. Talk to people in that trade before you spend money.",
  error: "We could not load your plan. Check your connection and try again.",
  retry: "Try again",
  savedSteps: "Your saved steps are below.",
  emptyText: "Tell us what you make or sell first.",
  emptyLink: "Start",
  sharedNote: "This plan was opened from a link.",
  adopt: "Use this as my plan",
  backToMine: "Back to my plan",
  sharedTicks: "The ticks show the steps the sender has done. If you use this plan, they are added to yours.",
  share: "Share my plan",
  shareNote: "The link shows your product, your state and the steps you have ticked. Nothing else.",
  shareCopied: "Link copied. Paste it in a message.",
  shareManual: "Copy this link:",
},
```

Which message is shown when the microphone gives nothing to use:

| `problem` | At the box | Beside a question |
|---|---|---|
| `not_heard` | `home.search.notHeard` | `voice.notHeardAnswer` |
| `not_matched` | (cannot happen) | `voice.notMatchedState` or `voice.notMatchedYesNo`, with the words heard |
| `voice_down` | `voice.downBox` | `voice.downAnswer` |
| `mic_off` | `home.search.micBlocked` | `voice.micOffAnswer` |
| `spent_visitor`, `spent_address`, `spent_site` (from a sentence or from speech) | `spent.<scope>` then `spent.box` | `spent.<scope>` then `spent.answer` |

The turn log is a `role="log"` box above "what we understood", about four lines high, scrollable, with the newest turn in view. Each turn is the question that was asked (from the dictionary) and what was heard, set to the right with `dir="auto"`; a turn the code could not read carries "Not understood". It is shown only in a conversation by voice.

Reused as they are: `home.search.speak`, `stop`, `listening`, `writing`, `micBlocked`, `notHeard`, `send`, `appliesIf`; `deals.signed` and `deals.inForce` for the footer's deal status; `schemes.call` and `schemes.email`; `gains.million`, `billion`, `under`.

### 6.5 What each part of `/plan` is made of

| Part | From |
|---|---|
| Strip | `draft`: first product name (one line, cut with an ellipsis, full name in `title`), `intake.states[state]` if set, `plan.stage[stage]`, link "Change" to `/{lang}/?change=1`. When `unchecked`: a border, "This is what we understood" above and "If something is not right, tap Change." below |
| Insight | `insights[0]` and 6.2 |
| The catch | `caveats` and 6.3 |
| Next steps | `actions` joined to the build-time actions. A real tick box per step, ticked when `saved.done[id]` exists; on a shared plan the boxes are disabled and ticked when the id is in `theirs`, and the count and meter are drawn only if the link carries a tick. Under the steps, on an own plan, "Share my plan" (2.7). One link per step. `ends_on` adds `plan.endsOn`. The link to `schemes/rodtep/list` gets `?q=<code or hs6>` |
| Who can help | `help`: name, phone as a `tel:` link, email as a `mailto:` link, and "For: <scheme names>" from the build-time schemes |
| More | Other insights; `schemes` as cards (name, summary and `needs` from the build-time schemes, link to `schemes/<slug>`); "Show the working" to `deals/eu/gains/?q=<hs6>`; `IecCheck` with `place="prompt"` for an own plan; "Check your Udyam (MSME) registration" (`RelayCheck`) for an own plan |
| Footer | `plan.checked` with `as_of`, and the deal status from `deal` with `deals.signed` or `deals.inForce` |
| Holding screen | `plan.hold*`, one link to `deals/eu/gains/`, the strip, and the footer built from the build-time deal |

Analytics use only names already allowed in `server/internal/events/events.go`: `intake_started`, `lookup_searched` and `lookup_empty` with `id: "home"`, `profile_confirmed` on entering `to_plan` by any way but "Continue", `results_viewed` on `plan_ready`, `step_done` with `id: <action id>` on a tick, `cta_clicked` through `data-cta`, `voice_started` on a tapped listen that got a microphone, `voice_no_speech`, `voice_failed`, `voice_retried`, and `profile_field_corrected` with `field` (`product`, `state` or `exports`) on a "Change". No event name is added, and nothing heard or typed is ever sent.

---

## 7. Catalogue files written by the ingest

SERVER produces these by running `make seed` and `make export`. WEB reads them and never edits them by hand.

### 7.1 `web/public/catalog/en/actions.json` (new)

```json
{
  "actions": [
    {
      "id": "dgft-account",
      "stages": ["not_exporting"],
      "title": "Create your DGFT account",
      "text": "One account on the DGFT website is the starting point for everything else. No documents are needed.",
      "link": { "label": "Show me how", "href": "guides/dgft-account" }
    },
    {
      "id": "refund-rate",
      "stages": ["exporting"],
      "scheme": "rodtep",
      "title": "Check the refund rate on your product",
      "text": "Look up your product code and see the RoDTEP refund rate and any cap.",
      "link": { "label": "Check my product codes", "href": "schemes/rodtep/list" }
    }
  ]
}
```

In file order. `scheme` is left out when there is none. A translated copy at `web/public/catalog/<lang>/actions.json` has the same shape with `title`, `text` and `link.label` translated.

### 7.2 `web/public/catalog/<lang>/schemes.json` (one more field)

Every scheme gains `"needs"`: the `needs` text from `matching.yaml`, or `""`. It comes from one new published field on `catalog.Scheme`, so `GET /v1/schemes` shows it too.
`needs` is **not** added to `proseKeys` in slice 1, so it stays English in every language and changes no language's translated share. Add it to `proseKeys` when translation is next run.

Nothing else in the exported files changes.

---

## 8. Who owns which files

| Owner | Files |
|---|---|
| SERVER | `server/**`, `data/seed/**`, `Makefile`, `run.sh`, `docs/SCHEMA.md`, and the generated files under `web/public/catalog/**` (only by running `make seed` and `make export`) |
| WEB | `web/**` except `web/public/catalog/**` |
| Tech lead | `docs/FLOW.md` |

There is no file both sides edit.

**SERVER, expected changes**

- `server/db/migrations/0016_actions.sql`: `catalog.action`. Additive only.
- `data/seed/actions.yaml`: section 5.
- `server/internal/ingest`: load and check actions in the seed; export `actions.json`; `actions.json` in `catalogueFiles`.
- `server/internal/catalog`: `needs` on the published scheme; a query for the lines under a set of codes with their scheme links; the duty query of 6.1; the newest trade row; reading actions and the deal header.
- `server/internal/plan` (new): request checks, the build of the answer, the handler, tests.
- `server/internal/intake`: `State` and `ExportsAlready` on `Result`; a check that a code is one of the 36; a way to ask whether a scheme fits without the limit of six. `ChooseSchemes` keeps its behaviour.
- `server/cmd/api/main.go`: the `/v1/plan` route with its rate limit, and the `words=1` switch.
- `docs/SCHEMA.md`: `catalog.action`, the new route, the two intake fields, the switch.
- `Makefile` and `run.sh`: no change is needed.

**WEB, expected changes**

- `web/lib/profile.ts`, `flow.ts`, `flow.test.ts`, `useFlow.ts`, `planApi.ts`, `bun-test.d.ts`.
- `web/lib/catalog.ts`: `getActions`, and `needs` on `Scheme`.
- `web/components`: `Intake.tsx`, `ProductPicker.tsx`, `PlanView.tsx`, `PlanBar.tsx`; `IecCheck.tsx` for profile v2.
- `web/app/[lang]/page.tsx`: the heading, the promise line and the search area are replaced by the intake. Every other section stays.
- `web/app/[lang]/plan/page.tsx` (new), `web/app/[lang]/layout.tsx` (adds `PlanBar` under the header; nothing removed).
- `web/dictionaries/en.ts`: `intake` and `plan`.
- `web/package.json`: the `test` script only.
- Nothing is deleted: `BusinessSearch.tsx`, `/start`, `JourneyBar` and every header link stay.

**WEB, second pass (29 Dec 2026)**

- New: `web/lib/hear.ts` and `hear.test.ts` (2.11), `web/lib/voice.test.ts` (rows 36 to 62 and the no-loop property), `web/lib/recorder.ts`, `web/lib/planCache.ts`, `web/lib/mark.ts`, `web/components/StatePicker.tsx` (2.12).
- Changed: `web/lib/flow.ts`, `flow.test.ts`, `useFlow.ts`, `listen.ts` (the `working` fix and a reader that can be kept between recordings; `BusinessSearch.tsx` uses it as before), `bun-test.d.ts`; `web/components/Intake.tsx`, `ProductPicker.tsx` (the recorder moved out; the mic state comes in as a prop), `PlanView.tsx`, `PlanBar.tsx`, `LangSwitch.tsx`; `web/app/[lang]/layout.tsx`, `web/app/[lang]/page.tsx`, `web/app/globals.css`; `web/dictionaries/en.ts`.
- Server: nothing. No page and no header link is removed. No dependency is added.

**Working side by side**

- SERVER does the migration, the seed and the export first, so `actions.json` exists early. Until it does, `getActions` returns `[]` and the page shows no steps.
- The API on `:8080` is an older build with no `/v1/plan` and no lookup route. Nobody restarts it. SERVER tests against its own build on `:8081`, started with `SARVAM_API_KEY` empty. WEB's browser tests answer `**/v1/plan`, `**/v1/intake` and `**/v1/deals/eu/lookup**` with `page.route`, using the examples in section 4.
- Nobody runs `bun run build`, `make translate` or `make translate-catalog`. Nobody calls the language service.

---

## 9. Acceptance checks

### 9.1 SERVER

1. `cd server && go build ./... && go vet ./... && go test ./...` pass. `make mocktest SARVAM_API_KEY=` passes.
2. `make migrate` applies `0016`. `catalog.action` exists and `role_api` can read it.
3. `make seed SARVAM_API_KEY=` loads 8 actions. A unit test shows the seed refusing: a repeated id, an unknown stage, a link to a guide that does not exist, and a stage with fewer than three unconditional actions.
4. `make export SARVAM_API_KEY=` writes `web/public/catalog/en/actions.json` in the shape of 7.1 with 8 actions in the order of 5.2. `hi/schemes.json`, `hi/guides.json`, `bn/schemes.json` and `bn/guides.json` still exist afterwards. No `hi/actions.json` is written. Every scheme in `en/schemes.json` has `needs`.
5. On a build at `:8081` with `SARVAM_API_KEY` empty, the two requests of 4.1 return the two worked answers field for field. (After 31 Dec 2026 the second differs as that section says.)
6. The outcome rule: `091030` gives `already_zero`; `100630` gives `excluded`; `720839` gives `quota`; `640399` gives `free_now` with 5 and 8; `999999` gives `no_line` with `market: null`; `020751` (every line partial) gives `partial`. Caveats follow 6.3 in each case.
7. Errors: unknown stage, a five-digit code, seven codes, no code for `exporting`, and state `XX` each give 400 with the body in 4.1. `no_business` with no codes gives 200 with empty lists. The 61st request in a minute gives 429.
8. `server/internal/plan` does not import `sarvam`. A test runs the build with no language client at all.
9. `words=1`: a test passes an embedding function that fails the test if it is called, and looks up a phrase no word matches. The answer is `by: "none"`. Without the switch the function is called.
10. Intake: a mock answer with state "Tamil Nadu" and exports "no" gives `"state":"TN"` and `"exports_already":"no"`; "Atlantis" gives `"state":""`. The prompt and the schema text are unchanged (the diff shows it).
11. A scheme whose `valid_to` is yesterday is in neither `schemes` nor `actions` of a plan (unit test with a fixed "today").
12. `docs/SCHEMA.md` describes `catalog.action`, `POST /v1/plan`, the intake fields and the switch.
13. Only processes SERVER started are stopped, by pid. `:8080` and `:3000` are untouched.

### 9.2 WEB

1. `cd web && bun test` and `bun run typecheck` pass. `bun run build` is not run.
2. `flow.test.ts` covers at least:
   - the table in this file equals `TRANSITIONS` (ids, from, event, guard, to);
   - every row fires once with the expected next state, and an event with no row returns the same object;
   - typed path: `INIT` home, `PICK`, `SET_EXPORTS`, `SET_STATE` ends in `to_plan` with `saved` committed; the same with `SKIP_STATE`;
   - an intake answer with all three facts: `to_plan` with `unchecked` when nothing is saved; `asking` with `asks` = `confirm` when a plan is saved or an answer was only remembered; `GO` moves on;
   - the "Change" path: `EDIT`, then `SET_STATE` stays in `asking`; `GO` moves on;
   - `NO_BUSINESS` then `SKIP_STATE` ends in `to_plan`; `asks` is `state`, never `exports`;
   - `prepares`: nothing while the state is open, both plans while only the export answer is open, one plan when complete; row 63;
   - intake: not a business, no product, failure, an unclear product (`CHOOSE` with an index, and `null` leading to `no_product`);
   - `/plan` entry: the five rows of the entry rule in 2.6, including adoption and `shared`;
   - `TICK` on and off, refused when shared or for an unknown id; `ADOPT`;
   - `PLAN_FAIL` `bad` and `down`; `RETRY`;
   - `START_AGAIN` clears stage, state, products, ticks and plan;
   - `migrate`: v1 yes, v1 no, v1 without `exporting`, junk, and a v2 with bad parts;
   - `readIntake`: one line, several lines under one six-digit code, lines under two codes, more than four groups, a `related` product, an unknown state;
   - `safeName` removes a PAN-shaped and a ten-digit string; `progress`; `shareQuery` and `parseQuery` round-trip;
   - ticks in a link: `ticked`, `shareQuery` with ticks and `parseDone` round-trip; a name, a PAN, a space or too many ids reads as no ticks; the entry rule's rows with ticks; `ADOPT` adds the sender's ticks and keeps the day of an own one.
3. Browser, typed path, with the routes stubbed: type "cotton t-shirts", tap the first match, pick "Tamil Nadu" in the state box, tap "Not yet". The address is `/en/plan/?code=610910&stage=not_exporting&state=TN`. **No request went to `/v1/intake`.** The lookup request carried `words=1`. The page shows the strip, "€7 billion" and "10%", four lines under "The catch", three steps with tick boxes and one link each, "Who can help" with three entries, "More" with six schemes and "Show the working" pointing to `/en/deals/eu/gains/?q=610910`, and "Checked on 28 Dec 2026".
4. Tick one step and reload: it is still ticked. Home shows "Your plan: 1 of 3 steps done" and "Continue". The plan bar shows on `/en/schemes/` and not on home or `/plan`.
5. Sentence path, `/v1/intake` stubbed with a state and an export answer, nothing saved: the plan opens with no further tap, its strip says "This is what we understood", and exactly one request went to `/v1/intake`. With a state only: the export question alone is drawn, and one tap opens the plan. With a plan already saved: the three facts and "Show my plan", and the saved plan is untouched until the tap.
6. An unclear product stub (lines under two six-digit codes) shows "Which is closest to your towels?" with at most four choices and "None of these".
7. `/v1/intake` answering 503 shows the `intake_down` message, keeps the sentence in the box and shows matches. Answering 402 `budget_exhausted` it shows the `spent_<scope>` message in the same place, sends nothing again by itself, and a typed product can still be picked; the same for `/v1/intake/voice`.
8. The chip, then "Skip": the address is `/en/plan/?stage=no_business`, the holding screen shows with a link to `/en/deals/eu/gains/`, and no request went to `/v1/intake` or `/v1/plan`.
9. A shared address in a fresh browser shows the plan and saves it. With a different plan already saved it shows the shared note, disabled tick boxes, "Use this as my plan" and "Back to my plan", and the saved profile is unchanged until "Use this as my plan".
10. `/v1/plan` failing shows `plan_error` with "Try again". With a saved plan the saved steps show and can be ticked. A 400 shows the empty screen.
11. With `{"exporting":"yes","iec":"active","checked":"2026-12-01"}` stored, every page loads, the IEC check still shows as active, and after any write the stored value has `v: 2` and `stage: "exporting"`.
12. After the sentence "Lakshmi Exports cotton tshirts PAN ABCDE1234F" (stubbed answer), the stored profile holds none of those words.
13. `/hi/` and `/hi/plan/` load with the new wording in English and no missing text.
14. `/en/start/`, `/en/schemes/`, `/en/deals/` and `/en/deals/eu/gains/` still answer 200. The header still has "Get started", "Schemes", "Deals" and the language menu. The home page still has "How it works", the deals box and the gains box.
15. The word "free" does not appear in `intake`, `plan` or `actions.yaml`. No string states a saving amount.
16. Test scripts live in the scratchpad folder, not in the repo. Only processes WEB started are stopped, by pid.

**Second pass.** The microphone is made in the page (a scripted clip per `getUserMedia` call: speech, quiet, long or refused), and `**/v1/intake`, `**/v1/intake/voice`, `**/v1/intake/speak`, `**/v1/intake/translate`, `**/v1/deals/eu/lookup**`, `**/v1/settings` and `**/e` are answered by the test. Viewport 360 by 740.

17. `voice.test.ts`: rows 36 to 62 each fire; the conversations of 2.6; a tap while the microphone is open; late events after a tap change nothing; typing never starts the microphone; no cycle without a tap and at most two openings; nothing heard reaches `saved`. `hear.test.ts`: the 36 names in English, Hindi and eight more scripts; old names and towns; ordinary words that must not match ("phone", "khushi", "चीनी", "cousin", "madrasa"); a "no" beside a name; yes and no per language; the state box filter.
18. One spoken sentence with all three facts: the plan opens with no tap after the mic. 1 voice request, 1 intake, 0 speak, 0 translate. The microphone opened once and is closed.
19. Spoken product only: the state question alone, listened for, with the state box and "Skip" on screen. "तमिलनाडु" is read as Tamil Nadu **with no second intake request**. Then the export question alone. A tap on "Yes" opens the plan.
20. Product, state and export answer all spoken: the plan after one tap in all. 3 voice requests, 1 intake.
21. Nobody speaks: the message, no request, and the microphone does not open again over 3.5 s. Two states said: "We heard “…”", the choices, "Not understood" in the log, no further listen. The speech service answering 503: the message, and a tap still answers.
22. Microphone refused at the box: the message, focus in the box, the typed path works, and no mic button on the questions. Refused on a listen the machine opened: no error, the question with its mic button.
23. "Stop and send", "Cancel" and a hidden page each close the microphone at once. A tap on a state while listening counts and closes it, and the next question is not listened for.
24. Typed start: `getUserMedia` is never called and `speechSynthesis.speak` is never called. "Listen to the question" appears only in a conversation by voice when the browser has a voice, and speaks with no request to `/v1/intake/speak`.
25. The state box: roles and ids valid; eight suggestions and no active option when empty; "oris" then Enter gives Odisha; "up", "pondi"; arrow keys wrap; Home, End, Escape, Tab; "No state matches"; rows at least 48px; no `<select>` anywhere in the flow.
26. "Change" on the plan: no second document, the three facts each with "Change", no form; changing the state returns to the facts; "Show my plan" keeps the ticks.
27. **No second document loads** anywhere in: the spoken paths, the typed path, "Change", "Continue", the logo, a header link, the plan bar, a step's page and Back, "Back to my plan" and browser Back from it, and the language menu (which keeps `?code=…`).
28. On the last answer, "Continue" and Back to the plan, no frame shows `boot`, `plan_loading`, the skeleton or the footer. With the plan API slowed to 2.5 s the held screen says "Opening your plan…" and the plan page then shows its skeleton.
29. Layout shift counted by the metric is under 0.02 on: home cold, home cold with a saved plan, `/plan` cold, `/schemes` cold with the plan bar, typing with matches landing, every move above.
30. After a spoken conversation the stored profile holds none of the words heard.

---

## 10. Decisions taken in this file

These go beyond the brief, or settle something it left open.

1. **`plan.actions` is stored in the profile**, next to `asOf`. Home needs the step ids to say "2 of 3 steps done" without a request.
2. **`stage` is optional in the profile.** A v1 profile may not have the answer. A saved plan always has one.
3. **A returning visitor is `start` with a saved plan**, not a state of its own. The banner is derived from `hasSaved`.
4. **A plan always has a product, unless the stage is `no_business`.** If the intake finds no product, the person is sent back to the box to pick one. A services business gets no plan in slice 1.
5. **"Which is closest" is asked only when the candidate lines differ at six digits.** The insight is read at six digits, so asking below that would cost a tap and change nothing shown.
6. **Tapping the last open answer opens the plan.** If nothing was open, "Show my plan" is needed. This keeps the typed path at one pick and two taps.
7. **A fourth caveat, `normal_rate`.** The stored duty is the EU's normal rate, and India may pay less today. The sentence says "normal duty" and the caveat says why that matters.
8. **`/v1/plan` returns action ids, not action text.** Text is catalogue prose and travels with the export, per language, like guides.
9. **`lang` is accepted by `/v1/plan` and unused**, so product names can be translated later without a new field.
10. **No prompt change.** `state` and `exports_already` are already read. The model's "no business" reading is not used; the chip covers it.
11. **The intake request is fixed to `reply: "en"` with no history.** One turn, and no paid translation of an answer the page does not show.
12. **Schemes past `valid_to` are dropped in the plan.** `docs/SCHEMA.md` already states this rule; the plan handler enforces it without touching `ChooseSchemes`.
13. **"Who can help" is the first three distinct helpdesks of the matched schemes**, labelled with the scheme they belong to.
14. **The eight suggested states** are Maharashtra, Gujarat, Tamil Nadu, Karnataka, Uttar Pradesh, Delhi, West Bengal and Rajasthan. This is an editorial pick, not a measured ranking. They are shown only while the state box is empty; every state is found by typing (second pass: they were chips beside a select).
15. **A shared link never replaces a saved plan by itself.** It is adopted only when nothing is saved, or when the person asks. The same holds for the ticks a link carries (31 Dec 2026): they become this device's ticks only where the plan does, at the same moment. They are added to the ticks already here, dated the day they were taken, and no tick is ever removed by a link.

**Second pass, 29 Dec 2026.** Two read-only reports came first: a measurement of the jitter, and a design for the conversation by voice. Where this file differs from them, the reason is given.

16. **All three facts in one sentence open the plan with no tap, if nothing is saved. Otherwise one tap.** The test was "fewest taps, but the person must be able to catch a wrong guess".
    - Opening the plan costs no tap when the reading is right, which is the usual case. The plan's strip shows the three facts first, and when they were read from a sentence it is marked "This is what we understood. If something is not right, tap Change." "Change" is now a move inside the site, straight to the three facts with "Change" beside each. A wrong reading costs four taps to put right, against three on a check screen, and a right one costs none against one.
    - The one case where a wrong reading could not be undone is a visitor who already has a plan: opening would replace what is saved. So when a plan is saved, or when the state or the export answer was only remembered and not said, the three facts are shown with "Show my plan" (rows 14 and 25). Nothing saved is replaced without a tap.
    - The voice design recommended a check screen in every case, and for the same case in voice mode a spoken "yes". Overruled for a new visitor: its main reason (the only repair was a full page load on a plain link) is gone, and the owner's complaint was being asked about what was already said.
    - **Added by the integration check, 29 Dec 2026:** a plan opened by a spoken last answer is marked the same way (rows 47 and 50). The words were read by speech recognition and the person leaves the question before seeing how they were read; a tapped last answer is not marked, because nothing was guessed.
17. **The last check is a tap, never a listen.** "Is this right?" is answered with "Show my plan". The voice design listened for "yes" there. Dropped: a tap is quicker than a transcription, costs nothing, cannot be misheard, and it removes a third time the microphone would open by itself.
18. **The microphone opens by itself after an answer is understood, at most twice, and for at most 10 seconds.** This is what makes it a conversation; the choices to tap are on screen throughout. After nothing heard, no match, a failure, a refusal or any tap, it waits for a tap. It needs a check on a real Android phone and a real iPhone that a headless browser cannot give: whether a second `getUserMedia` asks for permission again, and whether the sound level reads. Either failure falls back to the mic button with no message (2.7). To make every turn a tap instead, send rows 36, 48 and 51 to `asking`.
19. **The page does not speak the questions, and paid speech is never called.** See 2.11.
20. **A town counts as its state only when it is said plainly.** The voice design matched about 110 towns loosely. A scan of ordinary words found that short town names read loosely collide with them: "phone" with Pune, "khushi" with Kochi, "चीनी" (sugar) with Chennai, "cousin" with Cochin, "madrasa" with Madras. A town now counts loosely only when its key has six letters or more; a shorter one must match letter for letter, with its common spellings in other scripts listed. A state's own name keeps the looser match.
21. **Three more "never guess" rules** beyond the voice design: an answer with a "no" in it names no state ("Goa nahi"); a word for a people or a language is not a place ("Gujarati", "Bengali", so "I am Gujarati but I work in Mumbai" is Maharashtra); two words are not joined to make a short name ("go a" is not Goa).
22. **The plan is reached at its bare address and drawn from memory.** `/v1/plan` is asked for before the last tap where that takes at most two requests, and the home page holds still for at most 1.5 s while it arrives. The jitter report's fix 1, with one change: the wait is bounded, so a slow API never traps the person on the home page.
23. **Three of the jitter report's fixes were not taken**, for the reasons in 2.13: the cross-fade, the API header, and skipping the lookup for long text.
24. **"Listen to the question" uses the browser's voice in the language the wording is written in**, which is English until a language's wording is translated. A Hindi voice reading English text would be worse than no voice.

---

## Deviations

**29 Dec 2026, WEB**

- `web/components/ProductSearch.tsx` now reads `?q=` from the address (as `TariffSearch` does). Section 6.5 sends the step link to `schemes/rodtep/list/?q=<code>`, and that page ignored it. The file is not in the list in section 8.
- The home link "Or choose where to start yourself" sat inside the old search area and went with it. `/start` is still reached from "Get started" in the header.
- Reloading the home page while the tap questions are open returns to the box (`start`). The machine keeps the draft in memory only (2.3), so nothing else is possible without a new event. The plan page, the resume banner and "Change" all survive reload and the back button.
- `web/lib/planApi.ts` also exports two pure helpers, `cleanPlan` and `summary`, which turn the server's answer into the `PLAN_OK` event.

**29 Dec 2026, after test and review**

- Offline product matching also matches the group name, not only a line's own words (`ProductPicker.tsx`), so "t-shirts" finds something when the lookup is down. Goes beyond 2.9.
- For a product whose outcome is `quota`, the plan leaves out the duty sentence and the `normal_rate` catch line (`PlanView.tsx`). The stored rate on steel (50) looks like the beyond-quota rate. Deviates from 6.2 and 6.3 until the data is checked by hand.
- Enter in the box with one to three words and real matches moves to the first match instead of sending; the Send button always sends. Goes beyond 2.2, so a habit of pressing Enter does not spend a paid intake turn.
- The `restore` prop on the box was removed; it could put an old sentence back.
- The plan strip shows the product name on up to two lines, not one (6.5), so cotton and non-cotton products can be told apart.
- The `dgft-account` step text now says what DGFT is (5.2).

**29 Dec 2026, second pass**

- The first two deviations above still hold. The third (a reload of home while the questions are open returns to the box) still holds too.
- The plan strip can run to five lines when `unchecked` (6.5).
- The address after the last answer is `/{lang}/plan/` for an instant, then `/{lang}/plan/?code=…`. With storage blocked, a reload in that instant shows the empty screen; after it the address carries the plan as before (2.9).
- `anotherState` left `en.ts`; the translated files may still carry it and nothing reads it.
- Not checked on a real phone, in a production build, or against the real speech service: see decision 18 and 2.11.

**29 Dec 2026, integration check**

- A plan opened by a spoken last answer is marked "This is what we understood", like one opened from a sentence (rows 47 and 50, decision 16).
- An answer with a word of someone who is not sure is not read as yes or no: "not sure", "I do not know", "pata nahi" were read as "no". "OK" alone is no longer a yes (2.11).
- On the way to the plan the held screen adds no row to "This is what we understood", and the block beside a spoken question keeps one height while the microphone listens and while the words are written down (2.13).
- The seconds counter of a recording is hidden from screen readers. It was read out every second.
- The state box goes to the top of the screen when tapped on a touch screen, and tapping it closes an open microphone (2.2, 2.12). It also finds "j&k" and "u.p.".
- Left as it was: at 360px in English the header's home link has no width (the three links and the language menu take 317 of 320px), so the logo is not shown and cannot be tapped. It is squeezed up to about 393px, and whole in Hindi and Bengali at any width.

**29 Dec 2026, review**

- The matcher in `hear.ts` read ordinary words as places and as yes or no. It now also checks spelling, reads joined endings only from a list and only in Indian scripts, compares short forms as written, and ties five more yes and no words to their own language (2.11). 109 tests were added from the word-list findings.
- An automatic listen is not opened behind a hidden page, and a recorder that will not start closes the microphone (2.7, rules 4 and 5).
- The page stops speaking when the microphone opens (2.11).
- With reduced motion the listening dot, the skeleton and the Send spinner hold still.
- The header's home link is back on narrow phones (`web/app/[lang]/layout.tsx`). Up to 416px the three links are set tighter (15px text, 4px side padding), so the logo keeps its 28px beside them in all twelve languages at 360px. Where they still do not fit (320px in English, Tamil, Telugu, Kannada and Malayalam) the links go to a second row, and the page no longer scrolls sideways there. Above 416px nothing changed. The logo link is still 28px wide, under the 44px a tap target should have.

**29 Dec 2026, "Change" fixes**

- `asks` reads `editing` before `pending`: tapping "Change" on the state or exports answer while "Which is closest" is open now opens that question. Before, the button vanished and nothing opened.
- "Change" on the product no longer goes back to the empty box (row 26, `BACK`). It sends `EDIT` with question `product`: the product box opens under the summary, the other answers stay in view, and "Keep <product>" closes it. Rows 64 and 65 let a pick or a sentence replace the product from there. `BACK` stays in the table but the page no longer sends it.
- The "Which is closest" choices are worded for a reader: "Of cotton" reads "Made of cotton", "Of other textile materials" reads "Made of another fabric, such as polyester or a blend".

**29 Dec 2026, deployment under a path**

- The public site is served under `/sarvam/ineuro` (docs/DEPLOY.md). `web/lib/paths.ts` is the one place that knows: `base()` for the few addresses written by hand (the address to share in 2.7, "Back to my plan", the language links, the catalogue files, the first page's forward to a language), `inside()` for reading `location.pathname`. Unset, nothing changes.
- Storage keys carry the prefix `ineuro:` (3.1). `lang` and `profile` saved under the old names are copied across once, where the site has the address to itself.
- An allowance used up (the API's 402) is a `problem` value, `spent_visitor`, `spent_address` or `spent_site`, set by the same rows 15 and 55 that set `intake_down` and `voice_down` (2.2, 2.9, 6.4). No row, guard or state was added. `CLOSE` clears it like any microphone problem.
- A first-visit notice (`web/components/Notice.tsx`) and a privacy page (`/{lang}/privacy/`) are outside the machine. The notice is in the static page and is hidden before the first paint on a device that has seen it, the same way as the plan bar (2.13).

**31 Dec 2026, a link that carries progress**

- "Share my plan" on the plan page gives a link with the ticked steps in `done=` (2.7). No row, guard or state was added: rows 4, 5, 33, 34 and 35 change more of the context (`theirs`, and `saved.done`), `INIT` and `ADOPT` carry today's date as `on`, and the entry rule has one more row (2.6).
- The address in the address bar of an own plan still carries no ticks. Only the "Share my plan" link does.
- A plan opened from a link shows the sender's ticks in disabled boxes. "Use this as my plan" adds them to the ticks on the device (decision 15).
- The link preview (name, tagline, picture) is the same for every address of the site: the pages are static files, so the preview cannot say whose plan a link opens or how far it is.
- "Share my plan" is not offered on a plan that was itself opened from a link; the person can pass on the message they were sent.
