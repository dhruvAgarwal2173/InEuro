import { useSyncExternalStore } from "react";
import { FORMS, type Form } from "./businessForm";
import { STATES } from "./flow";
import { KEYS, stored } from "./paths";

// What the visitor has told us about their business, shared by every page.
// Kept in this browser only (localStorage): it is never sent to the server, and it holds
// answers to our questions, never a PAN, an IEC number, a firm name or anything typed or said.
export type Stage = "exporting" | "not_exporting" | "no_business";
export type IecAnswer =
  | "none" // says they have no IEC yet
  | "active" // DGFT showed it as valid
  | "problem"; // DGFT showed it as not valid, or has no such IEC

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
  /** Two-letter state code. Absent when skipped or never asked. */
  state?: string;
  /** At most 3. */
  products: SavedProduct[];
  iec?: IecAnswer;
  /** The day the IEC was last looked up, YYYY-MM-DD. */
  checked?: string;
  /** The legal form of the business, as the owner picked it. A PAN or GST number it was read from is never kept. */
  form?: Form;
  /** Step or licence id -> the day it was ticked, YYYY-MM-DD. A licence number is never kept. */
  done: Record<string, string>;
  /** The last plan the server returned for this stage, state and products: its steps, and its licences that can be ticked. */
  plan?: { asOf: string; actions: string[]; needs?: string[] };
}

/** The keys the flow machine owns. `iec` and `checked` belong to IecCheck, `form` to BusinessForm. */
export type Saved = Pick<ProfileV2, "stage" | "state" | "products" | "done" | "plan">;

export const EMPTY: ProfileV2 = { v: 2, products: [], done: {} };

const STAGES: readonly string[] = ["exporting", "not_exporting", "no_business"];
const IEC: readonly string[] = ["none", "active", "problem"];
const DAY = /^\d{4}-\d{2}-\d{2}$/;
const ID = /^[a-z0-9-]+$/;
const day = (v: unknown): v is string => typeof v === "string" && DAY.test(v);

/** Pure. Turns whatever is stored into a valid ProfileV2. Never throws. */
export function migrate(raw: unknown): ProfileV2 {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return EMPTY;
  const r = raw as Record<string, unknown>;
  const out: ProfileV2 = { v: 2, products: [], done: {} };
  if (IEC.includes(r.iec as string)) out.iec = r.iec as IecAnswer;
  if (day(r.checked)) out.checked = r.checked;
  if ((FORMS as readonly string[]).includes(r.form as string)) out.form = r.form as Form;
  // Before the plan became one list, licence ticks were kept apart under `held`. They are ticks like any other.
  if (r.held && typeof r.held === "object" && !Array.isArray(r.held)) {
    for (const [id, on] of Object.entries(r.held)) if (ID.test(id) && day(on)) out.done[id] = on;
  }
  if (r.v !== 2) {
    // v1: {exporting, iec, checked}
    if (r.v !== undefined) return EMPTY;
    if (r.exporting === "yes") out.stage = "exporting";
    else if (r.exporting === "no") out.stage = "not_exporting";
    return out;
  }
  if (STAGES.includes(r.stage as string)) out.stage = r.stage as Stage;
  if ((STATES as readonly string[]).includes(r.state as string)) out.state = r.state as string;
  for (const p of Array.isArray(r.products) ? r.products : []) {
    if (out.products.length >= 3) break;
    if (!p || typeof p !== "object" || !/^\d{6}$/.test(p.hs6) || typeof p.name !== "string" || p.name.length > 80) continue;
    const product: SavedProduct = { name: p.name, hs6: p.hs6 };
    if (typeof p.code === "string" && /^\d{8}$/.test(p.code) && p.code.startsWith(p.hs6)) product.code = p.code;
    out.products.push(product);
  }
  if (r.done && typeof r.done === "object" && !Array.isArray(r.done)) {
    for (const [id, on] of Object.entries(r.done)) if (ID.test(id) && day(on)) out.done[id] = on;
  }
  const plan = r.plan as { asOf?: unknown; actions?: unknown } | undefined;
  if (plan && typeof plan === "object" && day(plan.asOf) && Array.isArray(plan.actions) && plan.actions.length <= 6 && plan.actions.every((x) => typeof x === "string" && ID.test(x))) {
    out.plan = { asOf: plan.asOf, actions: plan.actions as string[] };
    const needs = (plan as { needs?: unknown }).needs;
    if (Array.isArray(needs) && needs.length > 0 && needs.length <= 12 && needs.every((x) => typeof x === "string" && ID.test(x))) out.plan.needs = needs as string[];
  }
  return out;
}

const KEY = KEYS.profile;
let current: ProfileV2 | undefined;
const listeners = new Set<() => void>();

export function readProfile(): ProfileV2 {
  if (current) return current;
  try {
    current = migrate(JSON.parse(stored("profile") || "null")); // also brings over a plan saved under the old key name
  } catch {
    current = EMPTY;
  }
  return current;
}

export function setProfile(change: Partial<ProfileV2>) {
  const now = readProfile();
  if ((Object.keys(change) as (keyof ProfileV2)[]).every((k) => now[k] === change[k])) return;
  current = { ...now, ...change, v: 2 };
  try {
    localStorage.setItem(KEY, JSON.stringify(current));
  } catch {}
  listeners.forEach((f) => f());
}

function subscribe(f: () => void) {
  listeners.add(f);
  // another tab of this site changed the answers
  const other = (e: StorageEvent) => {
    if (e.key !== KEY) return;
    current = undefined;
    f();
  };
  addEventListener("storage", other);
  return () => {
    listeners.delete(f);
    removeEventListener("storage", other);
  };
}

export function useProfile(): ProfileV2 {
  return useSyncExternalStore(subscribe, readProfile, () => EMPTY);
}
