// Plan answers kept in memory, so a move to /plan can draw the plan at once (docs/FLOW.md 2.7 and 2.13).
// POST /v1/plan reads the database only and costs nothing, so the page asks for it while the person
// is still answering. Nothing here is written to storage: it lives and dies with the page.
import { apiBase } from "./api";
import type { PlanRequest } from "./flow";
import { cleanPlan, type PlanResponse } from "./planApi";

/** What one visit carries from page to page. Memory only: a page load starts it again. */
export const visit = {
  /** a page of this site has already been drawn, so the next one is reached without a page load */
  inside: false,
  /** the plan about to open was read straight from one sentence (flow row 37) */
  unchecked: false,
};

export type PlanResult = { ok: true; answer: PlanResponse } | { ok: false; reason: "bad" | "down" };

const KEEP_MS = 10 * 60 * 1000;
const TIMEOUT_MS = 15000;

const held = new Map<string, { at: number; answer: PlanResponse }>();
const running = new Map<string, Promise<PlanResult>>();
const key = (body: PlanRequest) => JSON.stringify([body.stage, body.codes, body.state, body.lang]);

/** The answer already in memory for this request, with its age, or null. */
export function peek(body: PlanRequest): { answer: PlanResponse; ageMs: number } | null {
  const hit = held.get(key(body));
  if (!hit) return null;
  const ageMs = Date.now() - hit.at;
  if (ageMs > KEEP_MS) {
    held.delete(key(body));
    return null;
  }
  return { answer: hit.answer, ageMs };
}

/** Asks the server, or joins the request already running for the same plan. A failure is not kept. */
export function fetchPlan(body: PlanRequest, fresh = false): Promise<PlanResult> {
  const k = key(body);
  const hit = fresh ? null : peek(body);
  if (hit) return Promise.resolve({ ok: true, answer: hit.answer });
  const going = running.get(k);
  if (going) return going;
  const stop = new AbortController();
  const late = setTimeout(() => stop.abort(), TIMEOUT_MS);
  const wait = (async (): Promise<PlanResult> => {
    try {
      const res = await fetch(`${apiBase()}/v1/plan`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal: stop.signal });
      if (res.status === 400) return { ok: false, reason: "bad" };
      const answer = res.ok ? cleanPlan(await res.json()) : null;
      if (!answer) return { ok: false, reason: "down" };
      held.set(k, { at: Date.now(), answer });
      return { ok: true, answer };
    } catch {
      return { ok: false, reason: "down" };
    } finally {
      clearTimeout(late);
      running.delete(k);
    }
  })();
  running.set(k, wait);
  return wait;
}

/** Gets a plan ready without waiting for it. */
export function warm(body: PlanRequest): void {
  void fetchPlan(body);
}

/** Runs when the browser has nothing better to do, so getting ready never competes with the page itself. */
export function whenIdle(run: () => void): () => void {
  const w = window as Window & { requestIdleCallback?: (f: () => void, o?: { timeout: number }) => number; cancelIdleCallback?: (id: number) => void };
  if (w.requestIdleCallback) {
    const id = w.requestIdleCallback(run, { timeout: 2000 });
    return () => w.cancelIdleCallback?.(id);
  }
  const id = setTimeout(run, 300);
  return () => clearTimeout(id);
}
