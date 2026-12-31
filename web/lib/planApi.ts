// The answer of POST /v1/plan (docs/FLOW.md, section 4.1). Facts and ids only: every sentence
// shown with them comes from the dictionary, and step text comes from the published catalogue.
import type { PlanSummary } from "./flow";

export type Outcome = "free_now" | "staged" | "partial" | "quota" | "excluded" | "already_zero" | "no_line";

export interface Insight {
  id: string; // "<deal>:<hs6>"
  deal: string; // "eu"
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

export const NOTICE_STATUS = ["free", "free_with_conditions", "restricted", "prohibited", "mixed", "other"] as const;
/** The export policy of the goods after a notice. */
export type NoticeStatus = (typeof NOTICE_STATUS)[number];

/** One thing known about the export of a product: a rule row of ours, or a DGFT notice (server/internal/ingest/reconcile.go). */
export interface ExportFact {
  kind: "rule" | "notice";
  /** about the whole product, or only some kinds of it (then `goods` names them) */
  scope: "all" | "some";
  goods: string[];
  /** absent on a notice nobody has read yet */
  status?: NoticeStatus;
  says?: string;
  date: string;
  number: string;
  title: string;
  url: string;
  /** a rule row's id in the licences catalogue */
  licence: string;
  /** where in the source the decision is printed, a short phrase; "" when not recorded */
  look: string;
  /** what it asks the exporter to do, when it sets conditions */
  do: string[];
}
export const POSITIONS = ["", "free", "free_with_conditions", "restricted", "prohibited", "varies"] as const;
/** Everything known about the export of one product, reconciled into one position. `status` "" : nothing read says whether it may be exported. */
export interface ExportPosition {
  hs6: string;
  status: (typeof POSITIONS)[number];
  /** read facts, the one that decides first */
  facts: ExportFact[];
  /** recent notices nobody has read yet */
  pending: ExportFact[];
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
  /** what the products need before export, beyond the IEC: ids of the licences catalogue */
  /** null when the API that answered does not know about licences (an older build): never read that as "none needed" */
  licences: { id: string; need: "law" | "benefits" | "buyer" | "policy"; hs6: string[]; /** the products of which it is for some kinds only */ some: string[] }[] | null;
  /** official notices that changed the products' export policy in the last year, as published */
  /** `says` and `status`: what the notice decided, where it has been read by hand. Absent: only its title is known. */
  notices: { number: string; date: string; title: string; url: string; hs6: string[]; says?: string; status?: NoticeStatus }[];
  /** the reconciled position of each product that has one. null when the API that answered does not send it (an older build): then nothing is said either way */
  export: ExportPosition[] | null;
}

const codes = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x) => typeof x === "string" && /^\d{6}$/.test(x)) : []);
const list = <T>(v: T[] | null | undefined): T[] => (Array.isArray(v) ? v.filter((x) => x && typeof x === "object") : []);

const day = (v: unknown): v is string => typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v);
function fact(raw: unknown): ExportFact | null {
  const f = raw as Record<string, unknown> | null;
  if (!f || typeof f !== "object" || (f.kind !== "rule" && f.kind !== "notice") || !day(f.date)) return null;
  const text = (v: unknown, max: number) => (typeof v === "string" && v.length <= max ? v.trim() : "");
  const out: ExportFact = {
    kind: f.kind,
    scope: f.scope === "some" ? "some" : "all",
    goods: Array.isArray(f.goods) ? f.goods.filter((g): g is string => typeof g === "string" && g.length > 0 && g.length <= 90).slice(0, 4) : [],
    date: f.date,
    number: text(f.number, 40),
    title: text(f.title, 400),
    url: typeof f.url === "string" && /^https:\/\//.test(f.url) ? f.url : "",
    licence: typeof f.licence_id === "string" && /^[a-z0-9-]+$/.test(f.licence_id) && f.kind === "rule" ? f.licence_id : "",
    look: text(f.look, 70),
    do: Array.isArray(f.do) ? f.do.filter((d): d is string => typeof d === "string" && d.length >= 10 && d.length <= 170).slice(0, 3) : [],
  };
  // the sentence and the status travel together: one without the other is a fact nobody has read
  const says = text(f.says, 600);
  if (says && (NOTICE_STATUS as readonly string[]).includes(f.status as string)) {
    out.says = says;
    out.status = f.status as NoticeStatus;
  }
  if (out.kind === "rule" && !out.licence) return null;
  if (out.kind === "notice" && !out.url) return null; // a notice must be readable at its source
  return out;
}
/** The positions of an answer, cleaned. A position left with nothing in it is dropped. Pure. */
function positions(raw: unknown): ExportPosition[] | null {
  if (!Array.isArray(raw)) return null;
  const had = new Set<string>(); // one position for each product
  return raw.flatMap((r: Record<string, unknown> | null): ExportPosition[] => {
    if (!r || typeof r !== "object" || typeof r.hs6 !== "string" || !/^\d{6}$/.test(r.hs6) || had.has(r.hs6)) return [];
    const list = (v: unknown) => (Array.isArray(v) ? v.flatMap((x) => fact(x) ?? []) : []);
    const facts = list(r.facts).filter((f) => f.says);
    const pending = list(r.pending).filter((f) => f.kind === "notice" && !f.says && f.title);
    if (facts.length + pending.length === 0) return [];
    // a status nobody can explain is not shown: it must come with the read fact it rests on
    const status = (POSITIONS as readonly string[]).includes(r.status as string) && facts.length > 0 ? (r.status as ExportPosition["status"]) : "";
    had.add(r.hs6);
    return [{ hs6: r.hs6, status, facts, pending }];
  });
}

/** A plan answer with every list present, or null when it is not a plan at all. Pure. */
export function cleanPlan(raw: unknown): PlanResponse | null {
  const r = raw as Partial<PlanResponse> | null;
  if (!r || typeof r !== "object" || typeof r.as_of !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(r.as_of)) return null;
  const d: Partial<PlanResponse["deal"]> = r.deal && typeof r.deal === "object" ? r.deal : {};
  const str = (v: unknown) => (typeof v === "string" ? v : "");
  return {
    as_of: r.as_of,
    deal: { id: str(d.id), title: str(d.title), status: d.status === "in_force" ? "in_force" : "signed", since: str(d.since), checked: str(d.checked) },
    products: list(r.products).filter((p) => /^\d{6}$/.test(p.hs6)),
    insights: list(r.insights).filter((i) => i.duty && typeof i.duty === "object" && typeof i.hs6 === "string"),
    actions: list(r.actions).filter((a) => typeof a.id === "string" && /^[a-z0-9-]+$/.test(a.id)).slice(0, 6),
    schemes: list(r.schemes).filter((s) => typeof s.slug === "string"),
    help: list(r.help).map((h) => ({ name: str(h.name), phone: str(h.phone), email: str(h.email), schemes: Array.isArray(h.schemes) ? h.schemes.filter((x) => typeof x === "string") : [] })),
    caveats: Array.isArray(r.caveats) ? r.caveats.filter((x) => typeof x === "string") : [],
    licences: !Array.isArray(r.licences)
      ? null
      : list(r.licences)
      .filter((l) => typeof l.id === "string" && /^[a-z0-9-]+$/.test(l.id) && ["law", "benefits", "buyer", "policy"].includes(l.need))
      .map((l) => ({ id: l.id, need: l.need, hs6: codes(l.hs6), some: codes((l as { some?: unknown }).some) })),
    export: positions((r as { export?: unknown }).export),
    notices: list(r.notices)
      .filter((n) => typeof n.title === "string" && n.title && /^\d{4}-\d{2}-\d{2}$/.test(n.date) && /^https:\/\//.test(n.url))
      .slice(0, 5)
      .map((n) => {
        const base = { number: str(n.number), date: n.date, title: n.title, url: n.url, hs6: codes(n.hs6) };
        // the sentence and the status travel together: one without the other is not shown
        const said = typeof n.says === "string" && n.says.trim().length > 0 && n.says.length <= 320 && (NOTICE_STATUS as readonly string[]).includes(n.status as string);
        return said ? { ...base, says: n.says!.trim(), status: n.status } : base;
      }),
  };
}

/** What the flow machine keeps of a plan: its date, its step ids and the product names. Pure. */
export function summary(plan: PlanResponse): PlanSummary {
  const needs = (plan.licences ?? []).filter((l) => l.need !== "policy").map((l) => l.id).slice(0, 12);
  return {
    asOf: plan.as_of,
    actions: plan.actions.map((a) => a.id),
    ...(needs.length ? { needs } : {}),
    names: Object.fromEntries(plan.products.filter((p) => p.name).map((p) => [p.hs6, p.name])),
  };
}
