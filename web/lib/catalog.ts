// Build-time only: reads the exported catalogue JSON from public/catalog/<lang>/.
// Never import this from a client component.
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { defaultLang } from "./i18n";
import { base } from "./paths";

export const CATEGORIES = [
  "tax-refund",
  "duty-free-inputs",
  "finance",
  "insurance",
  "market-access",
  "certification",
  "state",
  "other",
] as const;
export type Category = (typeof CATEGORIES)[number];
export type Status = "active" | "expiring" | "expired" | "announced";
export type Verification = "primary" | "secondary" | "unverified";

/** href is a path inside the site without the language prefix, or an https address */
export interface SiteLink {
  label: string;
  href: string;
}

export interface Guide {
  prerequisites: string[];
  documents: string[];
  steps: { title: string; text: string; where: string; fields: { label: string; help: string }[]; link: SiteLink | null }[];
}

/** The short card at the top of a scheme page. */
export interface Glance {
  gets: string;
  who: string;
  first_step: string;
  key_points: string[];
}

export interface Contact {
  name: string;
  phone: string;
  email: string;
}

export interface Scheme {
  slug: string;
  name: string;
  body: string;
  category: Category;
  status: Status;
  valid_to: string | null;
  summary: string;
  benefit: string;
  eligibility_text: string;
  how_to_apply: string;
  portal_url: string;
  /** id of a reference list (e.g. RoDTEP product codes) shown with this scheme, or "" */
  lookup: string;
  /** Step-by-step walkthrough, when one has been written for this scheme */
  guide: Guide | null;
  /** 1 = the best scheme for a business that does not export yet; 0 = not one to start with */
  start_rank: number;
  /** The scheme asks for an Importer-Exporter Code: the page offers the "check your IEC" step */
  needs_iec: boolean;
  /** The few things worth remembering, shown before the detail */
  glance: Glance | null;
  /** Details the official sources do not state */
  not_published: string[];
  /** Official helpdesk for this scheme */
  contact: Contact | null;
  /** Conditions we cannot check for the visitor ("Applies if"), or "" */
  needs: string;
  sources: { title: string; url: string }[];
  verification: Verification;
  verified_at: string | null;
}

const cache = new Map<string, Scheme[]>();

export function getSchemes(lang: string): Scheme[] {
  // While developing, read the file every time so a fresh `make export` shows without a restart.
  const hit = process.env.NODE_ENV === "production" ? cache.get(lang) : undefined;
  if (hit) return hit;
  const file = (l: string) => join(process.cwd(), "public", "catalog", l, "schemes.json");
  const path = existsSync(file(lang)) ? file(lang) : file(defaultLang);
  const raw = JSON.parse(readFileSync(path, "utf8")) as { schemes?: Partial<Scheme>[] };
  const schemes = (raw.schemes ?? [])
    .filter((s) => typeof s.slug === "string" && s.slug)
    .map((s): Scheme => ({
      slug: s.slug as string,
      name: s.name || (s.slug as string),
      body: s.body ?? "",
      category: CATEGORIES.includes(s.category as Category) ? (s.category as Category) : "other",
      status: (["active", "expiring", "expired", "announced"] as const).includes(s.status as Status) ? (s.status as Status) : "active",
      valid_to: s.valid_to || null,
      summary: s.summary ?? "",
      benefit: s.benefit ?? "",
      eligibility_text: s.eligibility_text ?? "",
      how_to_apply: s.how_to_apply ?? "",
      portal_url: safeUrl(s.portal_url),
      lookup: typeof s.lookup === "string" && /^[a-z0-9-]+$/.test(s.lookup) ? s.lookup : "",
      guide: cleanGuide(s.guide),
      start_rank: Number.isInteger(s.start_rank) && (s.start_rank as number) > 0 ? (s.start_rank as number) : 0,
      needs_iec: s.needs_iec === true,
      glance: cleanGlance(s.glance),
      not_published: strings(s.not_published),
      contact: cleanContact(s.contact),
      needs: typeof s.needs === "string" ? s.needs : "",
      sources: (s.sources ?? []).filter((x) => x && safeUrl(x.url)).map((x) => ({ title: x.title || x.url, url: x.url })),
      verification: (["primary", "secondary"] as const).includes(s.verification as "primary") ? (s.verification as Verification) : "unverified",
      verified_at: s.verified_at || null,
    }));
  cache.set(lang, schemes);
  return schemes;
}

function cleanGlance(g: unknown): Glance | null {
  if (!g || typeof g !== "object") return null;
  const r = g as Record<string, unknown>;
  const text = (v: unknown) => (typeof v === "string" ? v.trim() : "");
  const glance = { gets: text(r.gets), who: text(r.who), first_step: text(r.first_step), key_points: strings(r.key_points) };
  return glance.gets || glance.who || glance.key_points.length ? glance : null;
}

// Only http(s) links are rendered; anything else in the data is dropped.
function safeUrl(u: unknown): string {
  return typeof u === "string" && /^https?:\/\//i.test(u) ? u : "";
}

export interface LookupMeta {
  id: string;
  title: string;
  source_title: string;
  source_url: string;
  effective_from: string | null;
  not_applied: { title: string; url: string }[];
  count: number;
}

// Reads only the header of a reference list at build time; the rows are fetched by the browser on the list page.
export function getLookupMeta(id: string): LookupMeta | null {
  const path = join(process.cwd(), "public", "catalog", "lookups", `${id}.json`);
  if (!existsSync(path)) return null;
  const raw = JSON.parse(readFileSync(path, "utf8"));
  return {
    id,
    title: raw.title ?? id,
    source_title: raw.source_title ?? "",
    source_url: safeUrl(raw.source_url),
    effective_from: raw.effective_from || null,
    not_applied: (raw.not_applied ?? []).filter((x: { url?: string }) => x && safeUrl(x.url)),
    count: Array.isArray(raw.rows) ? raw.rows.length : 0,
  };
}

const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === "string" && x.trim() !== "") : []);

function cleanGuide(g: unknown): Guide | null {
  if (!g || typeof g !== "object") return null;
  const r = g as Record<string, unknown>;
  const steps = (Array.isArray(r.steps) ? r.steps : [])
    .filter((x) => x && typeof x.title === "string" && x.title)
    .map((x) => ({
      title: x.title as string,
      text: typeof x.text === "string" ? x.text : "",
      where: typeof x.where === "string" ? x.where : "",
      fields: (Array.isArray(x.fields) ? x.fields : [])
        .filter((f: { label?: unknown }) => f && typeof f.label === "string" && f.label)
        .map((f: { label: string; help?: unknown }) => ({ label: f.label, help: typeof f.help === "string" ? f.help : "" })),
      link: cleanLink(x.link),
    }));
  const guide = { prerequisites: strings(r.prerequisites), documents: strings(r.documents), steps };
  return steps.length || guide.prerequisites.length || guide.documents.length ? guide : null;
}

function cleanContact(c: unknown): Contact | null {
  if (!c || typeof c !== "object") return null;
  const r = c as Record<string, unknown>;
  const str = (v: unknown) => (typeof v === "string" ? v.trim() : "");
  const contact = { name: str(r.name), phone: str(r.phone), email: /^[^@\s]+@[^@\s]+$/.test(str(r.email)) ? str(r.email) : "" };
  return contact.phone || contact.email ? contact : null;
}

// Internal paths are letters, digits, dashes and slashes only; anything else must be a full http(s) address.
function cleanLink(l: unknown): SiteLink | null {
  if (!l || typeof l !== "object") return null;
  const { label, href } = l as { label?: unknown; href?: unknown };
  if (typeof label !== "string" || typeof href !== "string" || !label) return null;
  return /^[a-z0-9-]+(\/[a-z0-9-]+)*$/.test(href) || safeUrl(href) ? { label, href } : null;
}

export interface GuidePage {
  slug: string;
  title: string;
  summary: string;
  guide: Guide;
  sources: { title: string; url: string }[];
  verification: Verification;
  not_published: string[];
  contact: Contact | null;
}

export interface Journey {
  id: string;
  title: string;
  short: string;
  intro: string;
  steps: { title: string; text: string; link: SiteLink | null }[];
}

export function getGuides(lang: string): { guides: GuidePage[]; journeys: Journey[] } {
  const file = (l: string) => join(process.cwd(), "public", "catalog", l, "guides.json");
  const path = existsSync(file(lang)) ? file(lang) : file(defaultLang);
  if (!existsSync(path)) return { guides: [], journeys: [] };
  const raw = JSON.parse(readFileSync(path, "utf8"));
  const guides = (Array.isArray(raw.guides) ? raw.guides : []).flatMap((g: Record<string, unknown>): GuidePage[] => {
    const guide = cleanGuide(g.guide);
    if (typeof g.slug !== "string" || !/^[a-z0-9-]+$/.test(g.slug) || !guide) return [];
    return [
      {
        slug: g.slug,
        title: typeof g.title === "string" && g.title ? g.title : (g.slug as string),
        summary: typeof g.summary === "string" ? g.summary : "",
        guide,
        sources: (Array.isArray(g.sources) ? g.sources : []).filter((x) => x && safeUrl(x.url)).map((x) => ({ title: x.title || x.url, url: x.url })),
        verification: g.verification === "primary" || g.verification === "secondary" ? g.verification : "unverified",
        not_published: strings(g.not_published),
        contact: cleanContact(g.contact),
      },
    ];
  });
  const journeys = (Array.isArray(raw.journeys) ? raw.journeys : []).flatMap((j: Record<string, unknown>): Journey[] => {
    if (typeof j.id !== "string" || !/^[a-z0-9-]+$/.test(j.id) || typeof j.title !== "string") return [];
    return [
      {
        id: j.id,
        title: j.title,
        short: typeof j.short === "string" ? j.short : "",
        intro: typeof j.intro === "string" ? j.intro : "",
        steps: (Array.isArray(j.steps) ? j.steps : [])
          .filter((x) => x && typeof x.title === "string")
          .map((x) => ({ title: x.title, text: typeof x.text === "string" ? x.text : "", link: cleanLink(x.link) })),
      },
    ];
  });
  return { guides, journeys };
}

/** One thing a product needs before export, beyond the IEC (data/seed/licences.yaml). */
export interface Licence {
  id: string;
  need: "law" | "benefits" | "buyer" | "policy";
  name: string;
  /** who issues it; "" for a policy row */
  body: string;
  text: string;
  /** the issuing body's own page */
  link: { label: string; url: string };
  /** an official public page where one can be looked up */
  check: { label: string; url: string } | null;
  /** a lookup this site can run from its own page, or "" */
  relay: string;
  checked: string;
  /** "restricted": not tied to tariff codes; for every product whose export needs DGFT's authorisation. "" otherwise */
  when: string;
}

// Written by `make export`. English until a language has its own copy; with no file the plan has no such section.
export function getLicences(lang: string): Licence[] {
  const file = (l: string) => join(process.cwd(), "public", "catalog", l, "licences.json");
  const path = existsSync(file(lang)) ? file(lang) : file(defaultLang);
  if (!existsSync(path)) return [];
  let raw: { licences?: unknown };
  try {
    raw = JSON.parse(readFileSync(path, "utf8"));
  } catch {
    return [];
  }
  const out = (v: unknown) => {
    const o = v as { label?: unknown; url?: unknown } | null;
    return o && typeof o.label === "string" && o.label && typeof o.url === "string" && /^https:\/\//.test(o.url) ? { label: o.label, url: o.url } : null;
  };
  return (Array.isArray(raw.licences) ? raw.licences : []).flatMap((l: Record<string, unknown>): Licence[] => {
    const link = out(l?.link);
    const need = l?.need;
    if (!l || typeof l.id !== "string" || !/^[a-z0-9-]+$/.test(l.id) || typeof l.name !== "string" || !l.name || !link) return [];
    if (need !== "law" && need !== "benefits" && need !== "buyer" && need !== "policy") return [];
    const s = (v: unknown) => (typeof v === "string" ? v : "");
    return [{ id: l.id, need, name: l.name, body: s(l.body), text: s(l.text), link, check: out(l.check), relay: s(l.relay), checked: s(l.checked), when: s(l.when) }];
  });
}

/** One step a plan can show under "Your next steps" (data/seed/actions.yaml). */
export interface Action {
  id: string;
  stages: string[];
  /** set when the step belongs to one scheme */
  scheme: string;
  title: string;
  text: string;
  /** one page inside the site, without the language prefix */
  link: SiteLink;
}

// The file is written by `make export`. A language without its own copy shows the English one;
// with no file at all the plan simply has no steps.
export function getActions(lang: string): Action[] {
  const file = (l: string) => join(process.cwd(), "public", "catalog", l, "actions.json");
  const path = existsSync(file(lang)) ? file(lang) : file(defaultLang);
  if (!existsSync(path)) return [];
  let raw: { actions?: unknown };
  try {
    raw = JSON.parse(readFileSync(path, "utf8"));
  } catch {
    return [];
  }
  return (Array.isArray(raw.actions) ? raw.actions : []).flatMap((a: Record<string, unknown>): Action[] => {
    const link = cleanLink(a?.link);
    if (!a || typeof a.id !== "string" || !/^[a-z0-9-]+$/.test(a.id) || typeof a.title !== "string" || !a.title || !link || /^https?:/i.test(link.href)) return [];
    return [{ id: a.id, stages: strings(a.stages), scheme: typeof a.scheme === "string" ? a.scheme : "", title: a.title, text: typeof a.text === "string" ? a.text : "", link }];
  });
}

/** One of India's trade deals with Europe, or the how-to page that goes with them. */
export interface Deal {
  slug: string;
  title: string;
  short: string;
  official_name: string;
  status: "in_force" | "signed" | "guide";
  since: string;
  summary: string;
  glance: Glance | null;
  sections: { title: string; intro: string; points: string[] }[];
  steps: { title: string; text: string; link: SiteLink | null }[];
  sources: { title: string; url: string }[];
  not_published: string[];
  contact: Contact | null;
  checked: string;
}

export function getDeals(lang: string): Deal[] {
  const file = (l: string) => join(process.cwd(), "public", "catalog", l, "deals.json");
  const path = existsSync(file(lang)) ? file(lang) : file(defaultLang);
  if (!existsSync(path)) return [];
  const raw = JSON.parse(readFileSync(path, "utf8"));
  const str = (v: unknown) => (typeof v === "string" ? v : "");
  return (Array.isArray(raw.deals) ? raw.deals : []).flatMap((d: Record<string, unknown>): Deal[] => {
    if (typeof d.slug !== "string" || !/^[a-z0-9-]+$/.test(d.slug) || typeof d.title !== "string") return [];
    if (d.status !== "in_force" && d.status !== "signed" && d.status !== "guide") return [];
    return [
      {
        slug: d.slug,
        title: d.title,
        short: str(d.short),
        official_name: str(d.official_name),
        status: d.status,
        since: str(d.since),
        summary: str(d.summary),
        glance: cleanGlance(d.glance),
        sections: (Array.isArray(d.sections) ? d.sections : [])
          .filter((x) => x && typeof x.title === "string")
          .map((x) => ({
            title: x.title,
            intro: str(x.intro),
            points: (Array.isArray(x.points) ? x.points : []).map((p: { text?: unknown }) => str(p?.text)).filter(Boolean),
          })),
        steps: (Array.isArray(d.steps) ? d.steps : [])
          .filter((x) => x && typeof x.title === "string")
          .map((x) => ({ title: x.title, text: str(x.text), link: cleanLink(x.link) })),
        sources: (Array.isArray(d.sources) ? d.sources : []).filter((x) => x && safeUrl(x.url)).map((x) => ({ title: x.title || x.url, url: x.url })),
        not_published: strings(d.not_published),
        contact: cleanContact(d.contact),
        checked: str(d.checked),
      },
    ];
  });
}

/** When the published catalogue was last written, e.g. "28 December 2026 at 4:46 am IST", or "" if unknown. */
export function catalogueUpdated(lang: string): string {
  const path = join(process.cwd(), "public", "catalog", defaultLang, "schemes.json");
  if (!existsSync(path)) return "";
  const at = new Date((JSON.parse(readFileSync(path, "utf8")) as { generated_at?: string }).generated_at ?? "");
  if (Number.isNaN(at.getTime())) return "";
  const show = (locale: string) =>
    new Intl.DateTimeFormat(locale, { dateStyle: "long", timeStyle: "short", timeZone: "Asia/Kolkata" }).format(at) + " IST";
  try {
    return show(lang === "en" ? "en-IN" : `${lang === "od" ? "or" : lang}-IN`);
  } catch {
    return show("en-IN");
  }
}


/** One 4-digit product group in a deal's "who gains most" list. */
export interface DealTop {
  heading: string;
  name: string;
  duty_min: number;
  duty_max: number;
  lines: number;
  day_one: number;
  free_year: number;
  from_india: number;
  from_all: number;
}
export interface DealTariffMeta {
  deal: string;
  src: string; // where the browser fetches the full list
  count: number;
  counts: Record<string, number>;
  top: DealTop[];
  name: string;
  url: string;
  notes_name: string;
  notes_url: string;
  trade: { name: string; page: string; year: number; credit: string; read_on: string } | null;
}

// Reads the summary of a deal's tariff schedule at build time; the lines themselves are fetched by the browser.
export function getDealTariff(deal: string): DealTariffMeta | null {
  if (!/^[a-z0-9-]+$/.test(deal)) return null;
  const path = join(process.cwd(), "public", "catalog", "deals", `${deal}-tariff.json`);
  if (!existsSync(path)) return null;
  const raw = JSON.parse(readFileSync(path, "utf8"));
  const src = raw.source ?? {};
  const num = (v: unknown) => (typeof v === "number" && Number.isFinite(v) ? v : 0);
  const str = (v: unknown) => (typeof v === "string" ? v : "");
  return {
    deal,
    src: base(`/catalog/deals/${deal}-tariff.json`),
    count: Array.isArray(raw.rows) ? raw.rows.length : 0,
    counts: Object.fromEntries(Object.entries(raw.counts ?? {}).map(([k, v]) => [k, num(v)])),
    top: (Array.isArray(raw.top) ? raw.top : [])
      .filter((x: DealTop) => x && typeof x.heading === "string" && typeof x.name === "string")
      .map((x: DealTop) => ({ heading: x.heading, name: x.name, duty_min: num(x.duty_min), duty_max: num(x.duty_max), lines: num(x.lines), day_one: num(x.day_one), free_year: num(x.free_year), from_india: num(x.from_india), from_all: num(x.from_all) })),
    name: str(src.name),
    url: safeUrl(src.url),
    notes_name: str(src.notes_name),
    notes_url: safeUrl(src.notes_url),
    trade: src.trade ? { name: str(src.trade.name), page: safeUrl(src.trade.page), year: num(src.trade.year), credit: str(src.trade.credit), read_on: str(raw.trade_read_on) } : null,
  };
}
