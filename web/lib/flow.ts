// The whole intake-to-plan flow as one pure state machine. The contract is docs/FLOW.md, section 2:
// TRANSITIONS below is the table in 2.6, row for row, and flow.test.ts fails if the two differ.
// No React, no storage, no network and no clock in this file. lib/useFlow.ts runs the effects.
import { hearState, hearYesNo } from "./hear"; // pure: reads a state or a yes/no out of a transcript
import type { Saved, SavedProduct, Stage } from "./profile"; // types only

export type At =
  | "boot" | "start" | "sending" | "asking" | "to_plan"
  | "listening" | "transcribing" | "unheard" | "mic_off" // the microphone, on top of start or asking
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
  code?: string; // set when the choice is a single tariff line
  label: string; // tariff wording, shown as the choice
  under: string; // the group it sits in, shown smaller
}
/** A product whose candidate lines differ at six digits. 2 to 4 choices. */
export interface Pending { name: string; choices: Choice[] }

export interface Draft {
  stage?: Stage;
  state?: string;
  stateAnswered: boolean; // a state was chosen, or "Skip" was tapped
  products: SavedProduct[];
  pending: Pending[];
}

export interface IntakeFacts {
  isBusiness: boolean;
  products: SavedProduct[];
  pending: Pending[];
  state?: string; // only a code in STATES
  exports?: boolean; // undefined when the answer says "unknown"
}

export interface PlanSummary {
  asOf: string;
  actions: string[];
  needs?: string[]; // the licences of the plan that can be ticked; absent when there are none
  names: Record<string, string>; // hs6 -> product name
}

export interface Query { code?: string; stage?: string; state?: string; change?: string; done?: string }

export interface Context {
  lang: string;
  page: Page;
  saved: Saved; // exactly what the machine stores on the device
  draft: Draft; // answers being collected on home, or the plan being shown
  text: string; // the sentence last sent. Memory only. Never stored.
  spokenIn: string; // the language speech recognition heard, or ""
  problem: Problem | null;
  shared: boolean; // the plan on screen came from a link and is not the saved one
  theirs: string[]; // the steps ticked in that link: the sender's progress, shown and not saved. Empty unless `shared`
  loaded: PlanSummary | null;
  voice: boolean; // the person started with the microphone: the questions that follow are listened for
  auto: boolean; // the microphone was opened by the machine after an answer, not by a tap
  editing: Ask | null; // an answer reopened with "Change"
  turns: Turn[]; // the last 6 things heard. Memory only. Never stored.
  unchecked: boolean; // the plan was opened from words the person has not seen read back: one sentence, or a spoken last answer
}
export interface Flow { at: At; ctx: Context }

export type Event =
  | { type: "INIT"; page: Page; lang: string; saved: Saved; query: Query; on: string; unchecked?: boolean } // `on`: today, YYYY-MM-DD
  | { type: "PICK"; product: SavedProduct }
  | { type: "SEND"; text: string; spokenIn?: string }
  | { type: "INTAKE_OK"; facts: IntakeFacts }
  | { type: "INTAKE_FAIL"; spent?: Spent } // `spent`: the API refused because an allowance is used up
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
  | { type: "ADOPT"; on: string } // `on`: today, YYYY-MM-DD
  | { type: "MIC" }
  | { type: "MIC_OFF" }
  | { type: "QUIET" }
  | { type: "CLIP" }
  | { type: "HEARD"; text: string; spokenIn: string }
  | { type: "VOICE_FAIL"; spent?: Spent }
  | { type: "CLOSE" }
  | { type: "EDIT"; question: Ask | null };

export type GuardName =
  | "always" | "onHome" | "onPlan" | "wantsChange" | "noSubject" | "noBusiness" | "canSend"
  | "hasSaved" | "notBusiness" | "factsEmpty" | "canChoose" | "leavesNone" | "completes"
  | "complete" | "validState" | "asksExports" | "bad" | "own" | "shared"
  | "answering" | "mustAsk" | "silent" | "canSpeak" | "canEdit" | "saidNothing" | "hearsState" | "hearsExports" | "leavesOpen";

/** One row of the table in docs/FLOW.md. `guard` is GuardName values joined by " & ". */
export interface Rule { id: number; from: At; on: Event["type"]; guard: string; to: At }

/** The 36 codes the server knows (server/internal/intake stateCodes). */
export const STATES = ["AN","AP","AR","AS","BR","CH","CG","DH","DL","GA","GJ","HR","HP","JK","JH","KA","KL","LA","LD","MP","MH","MN","ML","MZ","NL","OD","PY","PB","RJ","SK","TN","TS","TR","UP","UK","WB"] as const;
/** The eight chips, in this order. */
export const COMMON_STATES = ["MH","GJ","TN","KA","UP","DL","WB","RJ"] as const;
export const MAX_PRODUCTS = 3;
/** The most ticked ids a link may carry (a plan has at most 6 steps and MAX_NEEDS licences), and the longest one may be. */
export const MAX_NEEDS = 12;
export const MAX_TICKS = 18;
const MAX_ID = 40;

// Wire types, mirrored from docs/FLOW.md section 4.
export interface IntakeRequest { text: string; language: string; reply: "en"; owner_language: ""; asked: ""; history: [] }
export interface IntakeResponse {
  is_business: boolean;
  state: string; // "" or a code
  exports_already: "yes" | "no" | "unknown";
  products?: { name: string; kind: "own" | "related"; lines: { code: string; description: string; group: string }[] }[];
}
export interface PlanRequest { stage: Stage; codes: string[]; state: string; lang: string }

export type Effect =
  | { type: "intake"; body: IntakeRequest }
  | { type: "plan"; body: PlanRequest }
  | { type: "goto"; path: string } // path after "/{lang}/": "plan/"
  | { type: "listen"; ask: Ask; auto: boolean; maxMs: number } // open the microphone for one answer
  | { type: "voice" }; // send the clip just recorded to /v1/intake/voice

const STAGES: readonly string[] = ["exporting", "not_exporting", "no_business"];
const isState = (s: unknown): s is string => (STATES as readonly string[]).includes(s as string);

const noDraft: Draft = { stateAnswered: false, products: [], pending: [] };
const noSaved: Saved = { products: [], done: {} };

export const initial: Flow = {
  at: "boot",
  ctx: { lang: "en", page: "home", saved: noSaved, draft: noDraft, text: "", spokenIn: "", problem: null, shared: false, theirs: [], loaded: null, voice: false, auto: false, editing: null, turns: [], unchecked: false },
};

// ---- derived values --------------------------------------------------------------------------

export function complete(draft: Draft): boolean {
  return draft.pending.length === 0 && draft.stateAnswered && !!draft.stage && (draft.products.length > 0 || draft.stage === "no_business");
}

export function hasSubject(saved: Saved): boolean {
  return saved.stage === "no_business" || (!!saved.stage && saved.products.length > 0);
}

/** The state under the microphone states: `asking` once there is something to ask about, otherwise `start`. */
export function answering(draft: Draft): boolean {
  return draft.products.length > 0 || draft.pending.length > 0 || draft.stage === "no_business";
}

/**
 * The one thing on screen to answer. `asking` shows this and nothing else: a fact that is already known is
 * never asked again. "confirm" is "Is this right?" with "Show my plan", when every answer is in.
 */
export function asks(ctx: Pick<Context, "draft" | "editing">): Ask | "closest" | "confirm" {
  const { draft } = ctx;
  if (!answering(draft)) return "product";
  // an answer reopened with "Change" comes before anything still open, "which is closest" included
  if (ctx.editing) return ctx.editing;
  if (draft.pending.length) return "closest";
  if (!draft.stateAnswered) return "state";
  if (!draft.stage) return "exports";
  return "confirm";
}

/** Everything of the saved plan that has a tick box, in the plan's order: its steps, then its licences. */
export function tickable(saved: Saved): string[] {
  return [...new Set([...(saved.plan?.actions ?? []), ...(saved.plan?.needs ?? [])])];
}

export function progress(saved: Saved): { done: number; total: number } | null {
  const ids = tickable(saved);
  if (!ids.length) return null;
  return { done: ids.filter((id) => saved.done[id]).length, total: ids.length };
}

/** At most 80 characters, and nothing that looks like a PAN or an IEC number. */
export function safeName(name: string): string {
  const s = String(name ?? "").trim();
  if (/[a-z]{5}[0-9]{4}[a-z]/i.test(s) || /\d{10}/.test(s)) return "";
  return s.slice(0, 80).trim();
}

export function readIntake(res: IntakeResponse): IntakeFacts {
  const facts: IntakeFacts = { isBusiness: res?.is_business === true, products: [], pending: [] };
  if (isState(res?.state)) facts.state = res.state;
  if (res?.exports_already === "yes") facts.exports = true;
  else if (res?.exports_already === "no") facts.exports = false;
  const last = (group: string) => group.split(" > ").pop()!.trim();
  for (const p of Array.isArray(res?.products) ? res.products! : []) {
    if (facts.products.length + facts.pending.length >= MAX_PRODUCTS) break;
    const lines = (Array.isArray(p?.lines) ? p.lines : []).filter((l) => l && /^\d{6,8}$/.test(l.code));
    if (p.kind !== "own" || !lines.length) continue;
    const groups = new Map<string, typeof lines>();
    for (const l of lines) groups.set(l.code.slice(0, 6), [...(groups.get(l.code.slice(0, 6)) ?? []), l]);
    const name = safeName(p.name);
    const whole = (g: typeof lines) => (g.length === 1 && g[0].code.length === 8 ? g[0].code : undefined);
    if (groups.size === 1) {
      const [[hs6, g]] = [...groups];
      const code = whole(g);
      facts.products.push(code ? { name, hs6, code } : { name, hs6 });
      continue;
    }
    facts.pending.push({
      name,
      choices: [...groups].slice(0, 4).map(([hs6, g]): Choice => {
        const group = String(g[0].group ?? "");
        const code = whole(g);
        if (g.length === 1) return { hs6, ...(code ? { code } : {}), label: String(g[0].description ?? ""), under: last(group) };
        return { hs6, label: last(group), under: group.split(" > ")[0].trim() };
      }),
    });
  }
  return facts;
}

const codesOf = (products: SavedProduct[]) => products.map((p) => p.code ?? p.hs6);

export function planRequest(ctx: Context): PlanRequest {
  return { stage: ctx.draft.stage!, codes: codesOf(ctx.draft.products), state: ctx.draft.state ?? "", lang: ctx.lang };
}

/** The request for the plan saved on this device, or null when there is none to ask for. */
export function savedRequest(saved: Saved, lang: string): PlanRequest | null {
  if (!saved.stage || saved.stage === "no_business" || !saved.products.length) return null;
  return { stage: saved.stage, codes: codesOf(saved.products), state: saved.state ?? "", lang };
}

const UNDER_MIC: readonly At[] = ["asking", "listening", "transcribing", "unheard", "mic_off"];
/**
 * The plan requests the next tap can need, so the hook can ask for them while the person is still answering.
 * /v1/plan reads the database only: asking early costs nothing. The state question is not prepared for (37 answers).
 */
export function prepares(flow: Flow): PlanRequest[] {
  const { ctx } = flow;
  const { draft } = ctx;
  if (flow.at === "start") {
    const mine = savedRequest(ctx.saved, ctx.lang);
    return mine ? [mine] : [];
  }
  if (flow.at !== "to_plan" && !UNDER_MIC.includes(flow.at)) return [];
  if (!draft.products.length || draft.pending.length || draft.stage === "no_business" || !draft.stateAnswered) return [];
  if (draft.stage) return [planRequest(ctx)];
  return (["exporting", "not_exporting"] as const).map((stage) => planRequest({ ...ctx, draft: { ...draft, stage } }));
}

/** The steps and licences of the saved plan that are ticked, in the plan's order: the progress a link can carry. */
export function ticked(saved: Saved): string[] {
  return tickable(saved).filter((id) => saved.done[id]).slice(0, MAX_TICKS);
}

/** The plan as a query string. `done` adds the ticked step ids. Codes, a stage, a state and step ids: nothing a person typed or said. */
export function shareQuery(draft: Draft, done: string[] = []): string {
  const parts: string[] = [];
  if (draft.stage !== "no_business") parts.push("code=" + codesOf(draft.products).join(","));
  parts.push("stage=" + (draft.stage ?? ""));
  if (draft.state) parts.push("state=" + draft.state);
  if (done.length && draft.stage !== "no_business") parts.push("done=" + done.join(","));
  return parts.join("&");
}

/** The step ids a link says are ticked. One id that is not an id, or more than MAX_TICKS of them: none are read. */
export function parseDone(query: Query): string[] {
  if (typeof query.done !== "string" || !query.done || query.done.length > MAX_TICKS * (MAX_ID + 1)) return [];
  const ids = [...new Set(query.done.split(","))];
  return ids.length <= MAX_TICKS && ids.every((id) => id.length <= MAX_ID && /^[a-z0-9-]+$/.test(id)) ? ids : [];
}

export function parseQuery(query: Query): Draft | null {
  if (!STAGES.includes(query.stage as string)) return null;
  const draft: Draft = { stage: query.stage as Stage, stateAnswered: true, products: [], pending: [] };
  if (isState(query.state)) draft.state = query.state;
  if (draft.stage === "no_business") return draft;
  const codes = (query.code ?? "").split(",");
  if (codes.length > MAX_PRODUCTS || !codes.every((c) => /^(\d{6}|\d{8})$/.test(c))) return null;
  draft.products = codes.map((c) => (c.length === 8 ? { name: "", hs6: c.slice(0, 6), code: c } : { name: "", hs6: c }));
  return draft;
}

// ---- helpers for the rows --------------------------------------------------------------------

type Subject = { stage?: Stage; state?: string; products: SavedProduct[] };
const samePlan = (a: Subject, b: Subject) => a.stage === b.stage && a.state === b.state && codesOf(a.products).join() === codesOf(b.products).join();

const draftOf = (saved: Saved): Draft => ({ stage: saved.stage, state: saved.state, stateAnswered: true, products: saved.products, pending: [] });

/** Commit: the draft becomes what is saved. Ticks are kept; the plan is kept only if it is the same plan. */
function commit(saved: Saved, draft: Draft): Saved {
  const next: Saved = { stage: draft.stage, state: draft.state, products: draft.products, done: saved.done };
  if (saved.plan && samePlan(saved, draft)) next.plan = saved.plan;
  return next;
}

/** The link's ticks added to the saved ones, dated `on`. A tick already saved keeps its day; none is ever removed. */
function withTicks(saved: Saved, ids: string[], on: string): Saved {
  const fresh = ids.filter((id) => !saved.done[id]);
  return fresh.length ? { ...saved, done: { ...saved.done, ...Object.fromEntries(fresh.map((id) => [id, on])) } } : saved;
}

/** What /plan shows, from the address and what is saved (the entry rule in 2.6). null: nothing to show. `on` is today. */
function entry(saved: Saved, query: Query, on: string): { saved: Saved; draft: Draft; shared: boolean; theirs: string[] } | null {
  const asked = parseQuery(query);
  const mine = hasSubject(saved);
  if (!asked) return mine ? { saved, draft: draftOf(saved), shared: false, theirs: [] } : null;
  const ticks = asked.stage === "no_business" ? [] : parseDone(query);
  if (!mine) return { saved: withTicks(commit(saved, asked), ticks, on), draft: asked, shared: false, theirs: [] };
  if (!samePlan(saved, asked)) return { saved, draft: asked, shared: true, theirs: ticks };
  // the same plan: it is the sender's only if the link has a tick this device does not
  if (ticks.every((id) => saved.done[id])) return { saved, draft: draftOf(saved), shared: false, theirs: [] };
  return { saved, draft: draftOf(saved), shared: true, theirs: ticks };
}

/** The draft after one answer in `asking`. Any other event leaves it as it is. */
function answered(draft: Draft, event: Event): Draft {
  switch (event.type) {
    case "CHOOSE": {
      const [first, ...rest] = draft.pending;
      const c = event.choice === null ? undefined : first?.choices[event.choice];
      if (!first) return draft;
      const products = c ? [...draft.products, c.code ? { name: first.name, hs6: c.hs6, code: c.code } : { name: first.name, hs6: c.hs6 }] : draft.products;
      return { ...draft, products, pending: rest };
    }
    case "SET_STATE":
      return { ...draft, state: event.state, stateAnswered: true };
    case "SKIP_STATE":
      return { ...draft, state: undefined, stateAnswered: true };
    case "SET_EXPORTS":
      return { ...draft, stage: event.exports ? "exporting" : "not_exporting" };
    default:
      return draft;
  }
}

/** State and stage from an intake answer, merged into the draft (rows 13 and 14). */
function merged(draft: Draft, facts: IntakeFacts): Draft {
  return {
    ...draft,
    state: facts.state ?? draft.state,
    stateAnswered: draft.stateAnswered || !!facts.state,
    stage: facts.exports === undefined ? (draft.stage === "no_business" ? undefined : draft.stage) : facts.exports ? "exporting" : "not_exporting",
  };
}

const named = (products: SavedProduct[], names: Record<string, string>) =>
  products.some((p) => !p.name && names[p.hs6]) ? products.map((p) => (p.name ? p : { ...p, name: safeName(names[p.hs6] ?? "") })) : products;

const withoutBusinessStage = (draft: Draft): Draft => (draft.stage === "no_business" ? { ...draft, stage: undefined } : draft);

// ---- the table -------------------------------------------------------------------------------

export const TRANSITIONS: readonly Rule[] = [
  { id: 1, from: "boot", on: "INIT", guard: "onHome & wantsChange", to: "asking" },
  { id: 2, from: "boot", on: "INIT", guard: "onHome", to: "start" },
  { id: 3, from: "boot", on: "INIT", guard: "onPlan & noSubject", to: "plan_empty" },
  { id: 4, from: "boot", on: "INIT", guard: "onPlan & noBusiness", to: "plan_hold" },
  { id: 5, from: "boot", on: "INIT", guard: "onPlan", to: "plan_loading" },
  { id: 6, from: "start", on: "PICK", guard: "always", to: "asking" },
  { id: 7, from: "start", on: "SEND", guard: "canSend", to: "sending" },
  { id: 8, from: "start", on: "SEND", guard: "always", to: "start" },
  { id: 9, from: "start", on: "NO_BUSINESS", guard: "always", to: "asking" },
  { id: 10, from: "start", on: "CONTINUE", guard: "hasSaved", to: "to_plan" },
  { id: 11, from: "start", on: "START_AGAIN", guard: "hasSaved", to: "start" },
  { id: 12, from: "sending", on: "INTAKE_OK", guard: "notBusiness", to: "start" },
  { id: 13, from: "sending", on: "INTAKE_OK", guard: "factsEmpty", to: "start" },
  { id: 14, from: "sending", on: "INTAKE_OK", guard: "mustAsk & silent", to: "asking" },
  { id: 15, from: "sending", on: "INTAKE_FAIL", guard: "always", to: "start" },
  { id: 16, from: "asking", on: "CHOOSE", guard: "canChoose & leavesNone", to: "start" },
  { id: 17, from: "asking", on: "CHOOSE", guard: "canChoose & completes", to: "to_plan" },
  { id: 18, from: "asking", on: "CHOOSE", guard: "canChoose", to: "asking" },
  { id: 19, from: "asking", on: "SET_STATE", guard: "validState & completes", to: "to_plan" },
  { id: 20, from: "asking", on: "SET_STATE", guard: "validState", to: "asking" },
  { id: 21, from: "asking", on: "SKIP_STATE", guard: "completes", to: "to_plan" },
  { id: 22, from: "asking", on: "SKIP_STATE", guard: "always", to: "asking" },
  { id: 23, from: "asking", on: "SET_EXPORTS", guard: "asksExports & completes", to: "to_plan" },
  { id: 24, from: "asking", on: "SET_EXPORTS", guard: "asksExports", to: "asking" },
  { id: 25, from: "asking", on: "GO", guard: "complete", to: "to_plan" },
  { id: 26, from: "asking", on: "BACK", guard: "always", to: "start" },
  { id: 27, from: "plan_loading", on: "PLAN_OK", guard: "always", to: "plan_ready" },
  { id: 28, from: "plan_loading", on: "PLAN_FAIL", guard: "bad", to: "plan_empty" },
  { id: 29, from: "plan_loading", on: "PLAN_FAIL", guard: "always", to: "plan_error" },
  { id: 30, from: "plan_error", on: "RETRY", guard: "always", to: "plan_loading" },
  { id: 31, from: "plan_ready", on: "TICK", guard: "own", to: "plan_ready" },
  { id: 32, from: "plan_error", on: "TICK", guard: "own", to: "plan_error" },
  { id: 33, from: "plan_ready", on: "ADOPT", guard: "shared", to: "plan_ready" },
  { id: 34, from: "plan_hold", on: "ADOPT", guard: "shared", to: "plan_hold" },
  { id: 35, from: "plan_error", on: "ADOPT", guard: "shared", to: "plan_error" },
  { id: 36, from: "sending", on: "INTAKE_OK", guard: "mustAsk", to: "listening" },
  { id: 37, from: "sending", on: "INTAKE_OK", guard: "always", to: "to_plan" },
  { id: 38, from: "start", on: "MIC", guard: "always", to: "listening" },
  { id: 39, from: "asking", on: "MIC", guard: "canSpeak", to: "listening" },
  { id: 40, from: "asking", on: "EDIT", guard: "canEdit", to: "asking" },
  { id: 41, from: "listening", on: "CLIP", guard: "always", to: "transcribing" },
  { id: 42, from: "listening", on: "QUIET", guard: "always", to: "unheard" },
  { id: 43, from: "listening", on: "MIC_OFF", guard: "always", to: "mic_off" },
  { id: 44, from: "listening", on: "CLOSE", guard: "answering", to: "asking" },
  { id: 45, from: "listening", on: "CLOSE", guard: "always", to: "start" },
  { id: 46, from: "transcribing", on: "HEARD", guard: "saidNothing", to: "unheard" },
  { id: 47, from: "transcribing", on: "HEARD", guard: "hearsState & completes", to: "to_plan" },
  { id: 48, from: "transcribing", on: "HEARD", guard: "hearsState & leavesOpen", to: "listening" },
  { id: 49, from: "transcribing", on: "HEARD", guard: "hearsState", to: "asking" },
  { id: 50, from: "transcribing", on: "HEARD", guard: "hearsExports & completes", to: "to_plan" },
  { id: 51, from: "transcribing", on: "HEARD", guard: "hearsExports & leavesOpen", to: "listening" },
  { id: 52, from: "transcribing", on: "HEARD", guard: "hearsExports", to: "asking" },
  { id: 53, from: "transcribing", on: "HEARD", guard: "answering", to: "unheard" },
  { id: 54, from: "transcribing", on: "HEARD", guard: "always", to: "sending" },
  { id: 55, from: "transcribing", on: "VOICE_FAIL", guard: "always", to: "unheard" },
  { id: 56, from: "transcribing", on: "CLOSE", guard: "answering", to: "asking" },
  { id: 57, from: "transcribing", on: "CLOSE", guard: "always", to: "start" },
  { id: 58, from: "unheard", on: "MIC", guard: "always", to: "listening" },
  { id: 59, from: "unheard", on: "CLOSE", guard: "answering", to: "asking" },
  { id: 60, from: "unheard", on: "CLOSE", guard: "always", to: "start" },
  { id: 61, from: "mic_off", on: "CLOSE", guard: "answering", to: "asking" },
  { id: 62, from: "mic_off", on: "CLOSE", guard: "always", to: "start" },
  { id: 63, from: "plan_ready", on: "PLAN_OK", guard: "always", to: "plan_ready" },
  { id: 64, from: "asking", on: "PICK", guard: "always", to: "asking" },
  { id: 65, from: "asking", on: "SEND", guard: "canSend", to: "sending" },
];

/** The four microphone states sit on top of `start` or `asking`. */
const ON_TOP: readonly At[] = ["listening", "transcribing", "unheard", "mic_off"];
/** Events only the hook sends. They are never passed down to the state under the microphone. */
const FROM_HOOK: readonly Event["type"][] = ["INIT", "INTAKE_OK", "INTAKE_FAIL", "PLAN_OK", "PLAN_FAIL", "MIC_OFF", "QUIET", "CLIP", "HEARD", "VOICE_FAIL", "CLOSE"];
/** While the microphone is open or the words are being written down there is no mic button to tap. */
const MIC_BUSY: readonly At[] = ["listening", "transcribing"];

/** A spoken answer as the tap it stands for, or null when the words do not answer the question on screen. */
function heardAs(ctx: Context, e: Event): Event | null {
  if (e.type !== "HEARD") return null;
  const ask = asks(ctx);
  if (ask === "state") {
    const state = hearState(e.text, e.spokenIn);
    return state ? { type: "SET_STATE", state } : null;
  }
  if (ask === "exports") {
    const yes = hearYesNo(e.text, e.spokenIn);
    return yes === null ? null : { type: "SET_EXPORTS", exports: yes };
  }
  return null;
}
/** The draft an intake answer leaves (rows 14, 36 and 37). */
const afterIntake = (draft: Draft, facts: IntakeFacts): Draft => ({ ...merged(draft, facts), products: facts.products, pending: facts.pending });
const heard = (ctx: Context, e: Event, ok: boolean): Turn[] =>
  e.type !== "HEARD" ? ctx.turns : [...ctx.turns, { asked: asks(ctx) as Ask, heard: e.text.trim().slice(0, 200), ok }].slice(-6);

export const GUARDS: Record<GuardName, (ctx: Context, event: Event) => boolean> = {
  always: () => true,
  onHome: (_, e) => e.type === "INIT" && e.page === "home",
  onPlan: (_, e) => e.type === "INIT" && e.page === "plan",
  wantsChange: (_, e) => e.type === "INIT" && e.query.change === "1" && hasSubject(e.saved),
  noSubject: (_, e) => e.type === "INIT" && entry(e.saved, e.query, e.on) === null,
  noBusiness: (_, e) => e.type === "INIT" && entry(e.saved, e.query, e.on)?.draft.stage === "no_business",
  canSend: (_, e) => e.type === "SEND" && e.text.trim().length >= 3 && e.text.trim().length <= 1200,
  hasSaved: (ctx) => hasSubject(ctx.saved),
  notBusiness: (_, e) => e.type === "INTAKE_OK" && !e.facts.isBusiness,
  factsEmpty: (_, e) => e.type === "INTAKE_OK" && e.facts.products.length === 0 && e.facts.pending.length === 0,
  canChoose: (ctx, e) =>
    e.type === "CHOOSE" && ctx.draft.pending.length > 0 && (e.choice === null || (Number.isInteger(e.choice) && e.choice >= 0 && e.choice < ctx.draft.pending[0].choices.length)),
  leavesNone: (ctx, e) => {
    const after = answered(ctx.draft, e);
    return after.products.length === 0 && after.pending.length === 0;
  },
  completes: (ctx, e) => {
    const as = e.type === "HEARD" ? heardAs(ctx, e) : e;
    return !!as && !complete(ctx.draft) && complete(answered(ctx.draft, as));
  },
  complete: (ctx) => complete(ctx.draft),
  validState: (_, e) => e.type === "SET_STATE" && isState(e.state),
  asksExports: (ctx) => ctx.draft.stage !== "no_business",
  bad: (_, e) => e.type === "PLAN_FAIL" && e.reason === "bad",
  own: (ctx, e) => e.type === "TICK" && !ctx.shared && tickable(ctx.saved).includes(e.id),
  shared: (ctx) => ctx.shared,
  answering: (ctx) => answering(ctx.draft),
  // something still has to be shown before a plan opens: an unclear product, a fact the sentence did not give, or a saved plan it would replace
  mustAsk: (ctx, e) =>
    e.type === "INTAKE_OK" && !(e.facts.products.length > 0 && e.facts.pending.length === 0 && !!e.facts.state && e.facts.exports !== undefined && !hasSubject(ctx.saved)),
  // not by voice, or the next thing on screen is only ever tapped: "which is closest", or the last check when every answer is in
  silent: (ctx, e) => !ctx.voice || (e.type === "INTAKE_OK" && (e.facts.pending.length > 0 || complete(afterIntake(ctx.draft, e.facts)))),
  canSpeak: (ctx) => ctx.voice && (asks(ctx) === "state" || asks(ctx) === "exports"),
  canEdit: (ctx, e) =>
    e.type === "EDIT" && (e.question === null || (e.question === "product" && ctx.draft.stage !== "no_business") || (e.question === "state" && ctx.draft.stateAnswered) || (e.question === "exports" && !!ctx.draft.stage && ctx.draft.stage !== "no_business")),
  saidNothing: (ctx, e) => e.type === "HEARD" && e.text.trim().length < (answering(ctx.draft) ? 2 : 3),
  hearsState: (ctx, e) => heardAs(ctx, e)?.type === "SET_STATE",
  hearsExports: (ctx, e) => heardAs(ctx, e)?.type === "SET_EXPORTS",
  leavesOpen: (ctx, e) => {
    const as = heardAs(ctx, e);
    return !!as && !complete(answered(ctx.draft, as));
  },
};

/** "What changes in the context", by row id. */
const CHANGES: Record<number, (ctx: Context, event: Event) => Context> = {
  1: (ctx, e) => (e.type !== "INIT" ? ctx : { ...ctx, ...typed, page: e.page, lang: e.lang, saved: e.saved, draft: draftOf(e.saved) }),
  2: (ctx, e) => {
    if (e.type !== "INIT") return ctx;
    const s = e.saved;
    return { ...ctx, page: e.page, lang: e.lang, saved: s, draft: { stage: s.stage === "no_business" ? undefined : s.stage, state: s.state, stateAnswered: hasSubject(s), products: [], pending: [] } };
  },
  3: (ctx, e) => (e.type !== "INIT" ? ctx : { ...ctx, page: e.page, lang: e.lang, saved: e.saved }),
  4: enterPlan,
  5: enterPlan,
  6: (ctx, e) => (e.type !== "PICK" ? ctx : { ...ctx, ...typed, draft: { ...withoutBusinessStage(ctx.draft), products: [e.product], pending: [] }, problem: null }),
  7: (ctx, e) => (e.type !== "SEND" ? ctx : { ...ctx, ...typed, text: e.text.trim(), spokenIn: e.spokenIn ?? "", problem: null }),
  8: (ctx) => ({ ...ctx, problem: "too_short" }),
  9: (ctx) => ({ ...ctx, ...typed, draft: { ...ctx.draft, stage: "no_business", products: [], pending: [] }, problem: null }),
  10: (ctx) => ({ ...ctx, draft: draftOf(ctx.saved) }),
  11: (ctx) => ({ ...ctx, ...typed, saved: noSaved, draft: noDraft, problem: null }),
  12: (ctx) => ({ ...ctx, problem: "not_business" }),
  13: (ctx, e) => (e.type !== "INTAKE_OK" ? ctx : { ...ctx, draft: merged(ctx.draft, e.facts), problem: "no_product" }),
  14: intakeOk,
  15: (ctx, e) => ({ ...ctx, problem: spentBy(e) ?? "intake_down" }),
  16: (ctx, e) => ({ ...ctx, draft: answered(ctx.draft, e), problem: "no_product" }),
  17: answerAndCommit,
  18: answer,
  19: answerAndCommit,
  20: answer,
  21: answerAndCommit,
  22: answer,
  23: answerAndCommit,
  24: answer,
  25: answerAndCommit, // GO answers nothing, so this is the commit alone
  26: (ctx) => ({ ...ctx, editing: null, draft: { ...withoutBusinessStage(ctx.draft), products: [], pending: [] }, problem: null }),
  27: planOk,
  28: (ctx) => ctx,
  29: (ctx) => ctx,
  30: (ctx) => ctx,
  31: tick,
  32: tick,
  33: (ctx, e) => {
    const next = adopt(ctx, e);
    return ctx.loaded ? { ...next, saved: { ...next.saved, plan: kept(ctx.loaded) } } : next;
  },
  34: adopt,
  35: adopt,
  36: (ctx, e) => ({ ...intakeOk(ctx, e), auto: true }),
  37: (ctx, e) => {
    const next = intakeOk(ctx, e);
    return { ...next, saved: commit(next.saved, next.draft), unchecked: true };
  },
  38: (ctx) => ({ ...ctx, voice: true, auto: false, problem: null }),
  39: (ctx) => ({ ...ctx, auto: false, problem: null }),
  40: (ctx, e) => (e.type !== "EDIT" ? ctx : { ...ctx, editing: e.question }),
  41: (ctx) => ctx,
  42: (ctx) => ({ ...ctx, auto: false, problem: "not_heard" }),
  43: (ctx) => ({ ...ctx, voice: false, auto: false, problem: "mic_off" }),
  44: closed,
  45: closed,
  46: (ctx) => ({ ...ctx, auto: false, problem: "not_heard" }),
  47: (ctx, e) => ({ ...answerAndCommit({ ...ctx, turns: heard(ctx, e, true) }, heardAs(ctx, e)!), unchecked: true }),
  48: (ctx, e) => ({ ...answer({ ...ctx, turns: heard(ctx, e, true) }, heardAs(ctx, e)!), auto: true }),
  49: (ctx, e) => ({ ...answer({ ...ctx, turns: heard(ctx, e, true) }, heardAs(ctx, e)!), auto: false }),
  50: (ctx, e) => ({ ...answerAndCommit({ ...ctx, turns: heard(ctx, e, true) }, heardAs(ctx, e)!), unchecked: true }),
  51: (ctx, e) => ({ ...answer({ ...ctx, turns: heard(ctx, e, true) }, heardAs(ctx, e)!), auto: true }),
  52: (ctx, e) => ({ ...answer({ ...ctx, turns: heard(ctx, e, true) }, heardAs(ctx, e)!), auto: false }),
  53: (ctx, e) => ({ ...ctx, turns: heard(ctx, e, false), auto: false, problem: "not_matched" }),
  54: (ctx, e) => (e.type !== "HEARD" ? ctx : { ...ctx, turns: heard(ctx, e, true), text: e.text.trim().slice(0, 1200), spokenIn: e.spokenIn, auto: false, problem: null }),
  55: (ctx, e) => ({ ...ctx, auto: false, problem: spentBy(e) ?? "voice_down" }),
  56: closed,
  57: closed,
  58: (ctx) => ({ ...ctx, auto: false, problem: null }),
  59: closed,
  60: closed,
  61: closed,
  62: closed,
  63: planOk,
  64: (ctx, e) => (e.type !== "PICK" ? ctx : { ...ctx, ...typed, draft: { ...withoutBusinessStage(ctx.draft), products: [e.product], pending: [] }, problem: null }),
  65: (ctx, e) => (e.type !== "SEND" ? ctx : { ...ctx, ...typed, text: e.text.trim(), spokenIn: e.spokenIn ?? "", problem: null }),
};

const SPENT: readonly Spent[] = ["visitor", "address", "site"];
/** The problem a failed request leaves when the API said an allowance is used up, else null. */
const spentBy = (e: Event): Problem | null => ((e.type === "INTAKE_FAIL" || e.type === "VOICE_FAIL") && e.spent && SPENT.includes(e.spent) ? `spent_${e.spent}` : null);
/** Whose allowance a problem says is used up, or null for any other problem. Pure. */
export function spentScope(problem: Problem | null): Spent | null {
  const scope = problem?.startsWith("spent_") ? (problem.slice(6) as Spent) : null;
  return scope && SPENT.includes(scope) ? scope : null;
}
/**
 * Reads the API's "allowance used up" answer: status 402 with `{"error":{"code":"budget_exhausted","scope":...}}`.
 * Anything else (another status, another code, a scope this page does not know) is an ordinary failure: undefined. Pure.
 */
export function readSpent(status: number, body: unknown): Spent | undefined {
  if (status !== 402) return undefined;
  const error = (body as { error?: { code?: unknown; scope?: unknown } } | null)?.error;
  return error && error.code === "budget_exhausted" && SPENT.includes(error.scope as Spent) ? (error.scope as Spent) : undefined;
}

/** Typed mode: nothing is listened for, and nothing heard is kept. */
const typed = { voice: false, auto: false, editing: null, turns: [] as Turn[] };
function intakeOk(ctx: Context, e: Event): Context {
  return e.type !== "INTAKE_OK" ? ctx : { ...ctx, editing: null, draft: afterIntake(ctx.draft, e.facts), text: "" };
}
function planOk(ctx: Context, e: Event): Context {
  if (e.type !== "PLAN_OK") return ctx;
  const draft = { ...ctx.draft, products: named(ctx.draft.products, e.plan.names) };
  if (ctx.shared) return { ...ctx, loaded: e.plan, draft };
  return { ...ctx, loaded: e.plan, draft, saved: { ...ctx.saved, products: named(ctx.saved.products, e.plan.names), plan: kept(e.plan) } };
}
/** The microphone is closed and the state under it is back, with no message left over. */
function closed(ctx: Context): Context {
  const mic: Problem[] = ["not_heard", "not_matched", "voice_down", "mic_off", "spent_visitor", "spent_address", "spent_site"];
  return { ...ctx, auto: false, problem: ctx.problem && mic.includes(ctx.problem) ? null : ctx.problem };
}

/** What is saved of a loaded plan. */
const kept = (p: PlanSummary): NonNullable<Saved["plan"]> => (p.needs?.length ? { asOf: p.asOf, actions: p.actions, needs: p.needs.slice(0, MAX_NEEDS) } : { asOf: p.asOf, actions: p.actions });

function enterPlan(ctx: Context, e: Event): Context {
  const found = e.type === "INIT" ? entry(e.saved, e.query, e.on) : null;
  if (e.type !== "INIT" || !found) return ctx;
  return { ...ctx, page: e.page, lang: e.lang, ...found, unchecked: e.unchecked === true && !found.shared };
}
function answer(ctx: Context, e: Event): Context {
  return { ...ctx, editing: null, draft: answered(ctx.draft, e) };
}
function answerAndCommit(ctx: Context, e: Event): Context {
  const draft = answered(ctx.draft, e);
  return { ...ctx, editing: null, draft, saved: commit(ctx.saved, draft) };
}
function tick(ctx: Context, e: Event): Context {
  if (e.type !== "TICK") return ctx;
  const done = { ...ctx.saved.done };
  if (e.done) done[e.id] = e.on;
  else delete done[e.id];
  return { ...ctx, saved: { ...ctx.saved, done } };
}
/** The plan from the link becomes the saved one, and the sender's ticks are added to this device's. */
function adopt(ctx: Context, e: Event): Context {
  return { ...ctx, shared: false, theirs: [], saved: withTicks(commit(ctx.saved, ctx.draft), ctx.theirs, e.type === "ADOPT" ? e.on : "") };
}

/** The first row that matches the state, the event and the guard wins. No row: the same object comes back. */
export function transition(flow: Flow, event: Event): Flow {
  const rule = TRANSITIONS.find((r) => r.from === flow.at && r.on === event.type && r.guard.split(" & ").every((g) => GUARDS[g as GuardName](flow.ctx, event)));
  if (rule) return { at: rule.to, ctx: CHANGES[rule.id](flow.ctx, event) };
  // A microphone state has no row for a tap on an answer. The microphone is closed (its CLOSE row)
  // and the tap is handled by the state under it. If that state has no row for it either, nothing changes.
  if (ON_TOP.includes(flow.at) && !FROM_HOOK.includes(event.type) && !(event.type === "MIC" && MIC_BUSY.includes(flow.at))) {
    const under = transition(flow, { type: "CLOSE" });
    const next = transition(under, event);
    return next === under ? flow : next;
  }
  return flow;
}

/** What has to happen on entering a state. lib/useFlow.ts carries it out. */
export function effect(flow: Flow): Effect | null {
  const { ctx } = flow;
  if (flow.at === "sending") return { type: "intake", body: { text: ctx.text, language: ctx.spokenIn, reply: "en", owner_language: "", asked: "", history: [] } };
  // the bare address is the one the browser fetched ahead; the plan page reads what was just saved, then sets the address to share (FLOW.md 2.7)
  if (flow.at === "to_plan") return { type: "goto", path: "plan/" };
  if (flow.at === "plan_loading") return { type: "plan", body: planRequest(ctx) };
  if (flow.at === "listening") {
    const ask = asks(ctx) as Ask;
    return { type: "listen", ask, auto: ctx.auto, maxMs: ask === "product" ? 30000 : 10000 };
  }
  if (flow.at === "transcribing") return { type: "voice" };
  return null;
}
