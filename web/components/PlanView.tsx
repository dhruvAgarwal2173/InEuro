"use client";

import Link from "next/link";
import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import IecCheck, { type IecText } from "@/components/IecCheck";
import RelayCheck, { UDYAM_SITE, type RelayKind, type RelayText } from "@/components/RelayCheck";
import StatusBadge from "@/components/StatusBadge";
import { LeaveDialog, OutLink } from "@/components/OutLink";
import BusinessForm, { type FormText } from "@/components/BusinessForm";
import type { Dictionary } from "@/dictionaries/en";
import type { Licence, Status } from "@/lib/catalog";
import { dutyRange, euros } from "@/lib/money";
import { base } from "@/lib/paths";
import type { ExportFact, ExportPosition, Insight, PlanResponse } from "@/lib/planApi";
import { GROUPS, calm, groupOfLicence, groupOfStep, plainProducts, type Group } from "@/lib/readiness";
import { track } from "@/lib/track";
import { shareQuery, ticked } from "@/lib/flow";
import { today, useFlow } from "@/lib/useFlow";

export interface PlanAction {
  id: string;
  title: string;
  text: string;
  link: { label: string; href: string };
}
export interface PlanScheme {
  slug: string;
  name: string;
  summary: string;
  needs: string;
}
/** What the plan page is handed of the licences catalogue. */
export type NeedsLicence = Pick<Licence, "id" | "need" | "name" | "body" | "text" | "link" | "check" | "relay" | "checked" | "when">;
export type NeedsText = Dictionary["needs"];
type Helpdesk = PlanResponse["help"][number];
/** One line of the list: a step (`a`) or a licence (`l`), never both. */
type Item = { id: string; group: Group; help: Helpdesk[] } & ({ a: PlanAction; endsOn?: string; l?: undefined } | { l: NeedsLicence; many: string; partly: boolean; a?: undefined; endsOn?: undefined });

// DGFT's own page for the export policy of a tariff code. Opened in a new tab; nothing is read from it here.
const DGFT_POLICY = "https://www.dgft.gov.in/CP/?opt=itchs-import-export";
// The licences whose official lookup this page can run itself (the catalogue's `relay`).
const relays: RelayKind[] = ["drug-licence"];

export interface PlanText {
  plan: Dictionary["plan"];
  states: Record<string, string>;
  status: Record<Status, string>;
  appliesIf: string;
  call: string;
  email: string;
  signed: string;
  inForce: string;
  money: { million: string; billion: string; under: string };
}

const quiet = "inline-flex min-h-11 items-center font-semibold text-accent underline underline-offset-4";
const solid = "btn";
const arrow = (
  <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
    <path d="M5 12h14M13 6l6 6-6 6" />
  </svg>
);
const icon = (d: string, className: string) => (
  <svg aria-hidden="true" viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
    <path d={d} />
  </svg>
);
const spaced = (c: string) => (c.length > 6 ? `${c.slice(0, 4)} ${c.slice(4, 6)} ${c.slice(6)}` : `${c.slice(0, 4)} ${c.slice(4)}`);

/** A dictionary sentence with some of its {placeholders} set as elements (the bold numbers). */
function fill(text: string, parts: Record<string, ReactNode>): ReactNode[] {
  return text.split(/(\{[a-z]+\})/).map((piece, i) => {
    const key = /^\{[a-z]+\}$/.test(piece) ? piece.slice(1, -1) : "";
    return key in parts ? <span key={i}>{parts[key]}</span> : piece;
  });
}

// The plan page. It draws the flow machine's state (lib/flow.ts) and the server's facts; it decides nothing.
// The sentences are built here from the dictionary: the server sends numbers and ids only.
export default function PlanView({
  lang,
  locale,
  t,
  iec,
  form,
  needs,
  relay,
  licences,
  actions,
  schemes,
  credit,
  deal,
  deals,
}: {
  lang: string;
  locale: string;
  t: PlanText;
  iec: IecText;
  form: FormText;
  needs: NeedsText;
  relay: RelayText;
  licences: NeedsLicence[];
  actions: PlanAction[];
  schemes: PlanScheme[];
  /** who the trade figures are from */
  credit: { text: string; name: string; page: string } | null;
  /** the EU deal as published, for the screens that make no request */
  deal: { status: string; since: string; checked: string } | null;
  /** every deal with Europe as published: where each one stands */
  deals: { slug: string; title: string; status: string; since: string; checked: string }[];
}) {
  const { flow, send, plan, again, arrived } = useFlow("plan", lang);
  const { at, ctx } = flow;
  const { draft, saved, shared, theirs } = ctx;
  const P = t.plan;

  // After a move inside the site, focus goes to the heading, so a screen reader says where the person now is.
  // Not on a page load: there the browser starts at the top by itself.
  const heading = useRef<HTMLHeadingElement>(null);
  const settled = at !== "boot" && at !== "plan_loading";
  useEffect(() => {
    if (arrived && settled) heading.current?.focus({ preventScroll: true });
  }, [arrived, settled]);

  const date = (iso: string) => {
    const d = new Date(iso + "T00:00:00Z");
    return Number.isNaN(d.getTime()) ? iso : new Intl.DateTimeFormat(locale, { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(d);
  };
  const first = draft.products[0];

  // "Share my plan": the plan's address with the ticked steps added. A tap always copies the link and says so.
  // Where the phone has its own share sheet, that opens as well. Where the copy fails the link is shown, to be
  // copied by hand.
  const [sent, setSent] = useState<"" | "copied" | "manual">("");
  // The parts of the list the person opened or closed by hand. A part not in here is open only while it is the current one.
  const [opened, setOpened] = useState<Partial<Record<Group, boolean>>>({});
  // When a tick finishes a part, the next part opens and the page moves to it. `partNow` is the current part as
  // last drawn; `justTicked` says the change came from a tick on this screen, not from loading or adopting a plan.
  const partNow = useRef<Group | undefined>(undefined);
  const partWas = useRef<Group | undefined>(undefined);
  const justTicked = useRef(false);
  useEffect(() => {
    const to = partNow.current;
    if (!to && partWas.current && justTicked.current) setOpened({}); // the last tick of the list: every part closes
    if (to && partWas.current && to !== partWas.current && justTicked.current) {
      setOpened({}); // back to one open part: the new current one
      requestAnimationFrame(() => document.getElementById(`plan-part-${to}`)?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" }));
    }
    justTicked.current = false;
    partWas.current = to;
  });
  const link = () => location.origin + base(`/${lang}/plan/?${shareQuery(draft, ticked(saved))}`);
  const share = async () => {
    const url = link();
    setSent("");
    // Both need the tap itself, so both are started before anything is waited for: the copy first, then the sheet.
    let copy: Promise<void>;
    try {
      copy = navigator.clipboard.writeText(url);
    } catch (e) {
      copy = Promise.reject(e); // no clipboard here at all
    }
    if (typeof navigator.share === "function") {
      // A closed or refused share sheet is not an error: the link is already copied.
      try {
        navigator.share({ title: document.title, url }).catch(() => {});
      } catch {}
    }
    try {
      await copy;
      setSent("copied");
    } catch {
      setSent("manual");
    }
  };

  const title = (
    <h1 ref={heading} tabIndex={-1} className="text-2xl font-bold leading-tight tracking-tight sm:text-[1.75rem]">
      {P.title}
    </h1>
  );
  // One shape for the wait, in `boot` and in `plan_loading`: where the strip goes, then the plan's blocks.
  // It is shown only if the wait lasts a quarter of a second, so a plan that is ready at once never flashes it.
  const skeleton = (
    <div aria-hidden="true" className="after-wait mt-8 space-y-3" data-skeleton>
      <div className="h-32 animate-pulse rounded-2xl bg-soft" />
      <div className="h-56 animate-pulse rounded-2xl bg-soft" />
      <div className="h-40 animate-pulse rounded-2xl bg-soft" />
    </div>
  );

  if (at === "boot") {
    return (
      <div data-flow={at} aria-busy="true">
        {title}
        <div className="mt-5 min-h-[5.75rem]" />
        {skeleton}
      </div>
    );
  }

  if (at === "plan_empty") {
    return (
      <div data-flow={at}>
        {title}
        <p className="mt-5 text-lg">{P.emptyText}</p>
        <Link href={`/${lang}/`} data-cta="plan_start" className={`mt-5 ${solid}`}>
          {P.emptyLink}
          {arrow}
        </Link>
      </div>
    );
  }

  const strip = (
    <div className={`card mt-5 flex min-h-[5.75rem] flex-wrap items-center gap-x-2 px-4 py-1 ${ctx.unchecked ? "border-2 border-box-edge" : ""}`} data-strip data-unchecked={ctx.unchecked ? "" : undefined}>
      {/* The plan was opened straight from one sentence, or from a spoken last answer: say so, where a wrong reading can be put right. */}
      {ctx.unchecked && <span className="basis-full pt-2 text-sm font-semibold text-muted">{P.understood}</span>}
      {first && (
        <span title={first.name || undefined} className="min-w-0 basis-full line-clamp-2 pt-2 font-semibold">
          {first.name || spaced(first.code ?? first.hs6)}
          {draft.products.length > 1 && ` +${draft.products.length - 1}`}
        </span>
      )}
      <span className="min-w-0 py-2 text-[0.9375rem] text-muted">{[draft.state ? (t.states[draft.state] ?? draft.state) : "", draft.stage ? P.stage[draft.stage] : ""].filter(Boolean).join(" · ")}</span>
      {!shared && (
        // followed inside the site, with no page load: the home page reads `change=1` when it starts
        <Link href={`/${lang}/?change=1`} data-cta="plan_change" className={`ml-auto ${quiet}`}>
          {P.change}
        </Link>
      )}
      {ctx.unchecked && <span className="basis-full pb-2 text-sm text-muted">{P.understoodFix}</span>}
    </div>
  );

  const sharedBar = shared && (
    <div className="card mt-4 border-2 border-box-edge p-4" data-shared>
      <p className="font-semibold">{P.sharedNote}</p>
      {theirs.length > 0 && <p className="mt-1 text-[0.9375rem] text-muted">{P.sharedTicks}</p>}
      <div className="mt-2 flex flex-wrap items-center gap-x-5 gap-y-1">
        <button type="button" onClick={() => send({ type: "ADOPT", on: today() })} data-cta="plan_adopt" className={solid}>
          {P.adopt}
        </button>
        {/* the same page at its bare address: the machine starts again and reads the saved plan */}
        <a
          href={base(`/${lang}/plan/`)}
          onClick={(e) => {
            if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
            e.preventDefault();
            history.pushState(null, "", base(`/${lang}/plan/`));
            again();
          }}
          className={quiet}
        >
          {P.backToMine}
        </a>
      </div>
    </div>
  );

  // Only on the person's own plan. The answer is said aloud to a screen reader, and stays until the next tap.
  const shareBox = !shared && (
    <div className="mt-6" data-share>
      <button type="button" onClick={share} data-cta="plan_share" className="btn-quiet">
        {icon("M12 15V3.5M7.5 8L12 3.5 16.5 8M5 12.5v6a1.5 1.5 0 0 0 1.5 1.5h11a1.5 1.5 0 0 0 1.5-1.5v-6", "size-5 shrink-0 text-accent")}
        {P.share}
      </button>
      <p className="mt-2 text-sm text-muted">{P.shareNote}</p>
      <div role="status">
        {sent === "copied" && <p className="mt-2 font-semibold text-ok">{P.shareCopied}</p>}
        {sent === "manual" && (
          <label className="mt-2 block text-sm font-semibold">
            {P.shareManual}
            <input readOnly value={link()} onFocus={(e) => e.target.select()} className="mt-1 block min-h-11 w-full rounded-lg border border-edge bg-surface px-3 font-normal" />
          </label>
        )}
      </div>
    </div>
  );

  const dealStatus = (d: { status: string; since: string }) => (d.since ? (d.status === "in_force" ? t.inForce : t.signed).replace("{date}", d.since) : "");
  const footer = (checked: string, d: { status: string; since: string } | null) => (
    <p className="mt-12 border-t border-line pt-4 text-sm text-muted" data-plan-footer>
      {checked && P.checked.replace("{date}", checked)} {d && dealStatus(d)}
    </p>
  );

  if (at === "plan_hold") {
    return (
      <div data-flow={at}>
        {title}
        {strip}
        {sharedBar}
        <h2 className="mt-8 text-2xl font-bold">{P.holdTitle}</h2>
        <p className="mt-3 text-lg">{P.holdText}</p>
        <Link href={`/${lang}/deals/eu/gains/`} data-cta="plan_hold_gains" className={`mt-5 ${solid}`}>
          {P.holdLink}
          {arrow}
        </Link>
        <p className="mt-6 rounded-2xl bg-soft p-4">{P.holdCatch}</p>
        {shareBox}
        {footer(deal?.checked ?? "", deal)}
      </div>
    );
  }

  // One line of the list with its tick box: a step of the catalogue, or a licence the product needs.
  // The tick is saved on this device; a shared plan's boxes are off.
  // `next` is the first line not yet ticked: it alone carries the page's main button.
  const isDone = (id: string) => (shared ? theirs.includes(id) : !!saved.done[id]); // on a plan from a link: the sender's tick, shown and not changed
  const outside = (href: string, label: string, cta: string) => (
    <OutLink href={href} className={quiet} cta={cta}>
      {label}
    </OutLink>
  );
  const desk = (h: Helpdesk) => (
    <p className="flex flex-wrap gap-2">
      {h.phone && (
        <a href={`tel:${h.phone.replace(/[^\d+]/g, "")}`} data-cta="plan_call" className="act">
          {icon("M6.5 3.5h3l1.5 4-2 1.5a11 11 0 0 0 6 6l1.5-2 4 1.5v3a2 2 0 0 1-2 2A15.5 15.5 0 0 1 4.5 5.5a2 2 0 0 1 2-2z", "size-[1.125rem] shrink-0")}
          <span className="min-w-0">
            {t.call} {h.phone}
          </span>
        </a>
      )}
      {h.email && (
        <a href={`mailto:${h.email}`} data-cta="plan_email" className="act">
          {icon("M4 6h16v12H4zM4 7l8 6 8-6", "size-[1.125rem] shrink-0")}
          <span className="min-w-0">
            {t.email} {h.email}
          </span>
        </a>
      )}
    </p>
  );
  const line = (x: Item, next: boolean) => {
    const done = isDone(x.id);
    const code = first ? (first.code ?? first.hs6) : "";
    // On a phone: as wide as the card's text column and the tick box together. On a wider screen: its own width, under the text.
    const wide = "btn -ml-10 mt-3 w-[calc(100%+2.5rem)] justify-between text-left sm:ml-0 sm:w-fit sm:min-w-64";
    return (
      <li
        key={x.id}
        className="card p-4 data-[done]:border-transparent data-[done]:bg-ok-bg data-[done]:shadow-none data-[next]:border-2 data-[next]:border-box-edge data-[next]:p-[15px]"
        data-step={x.id}
        data-kind={x.l ? "need" : "step"}
        data-done={done ? "" : undefined}
        data-next={next ? "" : undefined}
      >
        {next && <p className="mb-1.5 pl-10 text-sm font-bold uppercase tracking-wide text-accent">{P.nextLabel}</p>}
        <label className={`flex min-h-11 items-start gap-3 ${shared ? "" : "cursor-pointer"}`}>
          <input
            type="checkbox"
            checked={done}
            disabled={shared}
            onChange={(e) => {
              if (e.target.checked) track("step_done", { id: x.id });
              justTicked.current = e.target.checked;
              send({ type: "TICK", id: x.id, done: e.target.checked, on: today() });
            }}
            className="tick mt-0.5 size-7 shrink-0"
          />
          <span className="min-w-0">
            <span className="block text-lg font-semibold">{x.a ? x.a.title : x.l.name}</span>
            {done && <span className="block text-sm font-semibold text-ok">{P.done}</span>}
          </span>
        </label>
        {x.a && (
          <div className="pl-10">
            {x.a.text && <p className="mt-1">{x.a.text}</p>}
            {x.endsOn && <p className="mt-1 text-sm text-warn">{P.endsOn.replace("{date}", date(x.endsOn))}</p>}
            {(() => {
              const href = `/${lang}/${x.a.link.href}/` + (x.a.link.href === "schemes/rodtep/list" && code ? `?q=${code}` : "");
              return next ? (
                <Link href={href} data-cta="plan_step" className={wide}>
                  {x.a.link.label}
                  {arrow}
                </Link>
              ) : (
                <Link href={href} data-cta="plan_step" className={quiet}>
                  {x.a.link.label}
                </Link>
              );
            })()}
            {x.help.map((h) => (
              <div key={h.phone + h.email} className="mt-3 border-t border-line pt-3" data-help>
                <p className="mb-2 text-sm text-muted">{P.helpAsk.replace("{name}", h.name)}</p>
                {desk(h)}
              </div>
            ))}
          </div>
        )}
        {x.l && (
          <div className="pl-10" data-need-kind={x.l.need}>
            <p className="text-sm text-muted">
              <span className="font-semibold text-ink">{needs.tag[x.l.need]}</span>
              {[x.l.body && needs.issuedBy.replace("{body}", x.l.body), x.many && needs.forProducts.replace("{products}", x.many), x.partly && needs.someKinds].filter(Boolean).map((v) => ` · ${v}`)}
            </p>
            <p className="mt-1">{x.l.text}</p>
            {x.l.checked && <p className="mt-1 text-sm text-muted">{needs.readOn.replace("{date}", x.l.checked)}</p>}
            {next ? (
              <OutLink href={x.l.link.url} cta="need_link" className={wide}>
                {x.l.link.label}
                {arrow}
              </OutLink>
            ) : (
              <p className="mt-1">{outside(x.l.link.url, x.l.link.label, "need_link")}</p>
            )}
            {x.l.check && <p>{outside(x.l.check.url, x.l.check.label, "need_check")}</p>}
            {!shared && x.l.check && relays.includes(x.l.relay as RelayKind) && <RelayCheck kind={x.l.relay as RelayKind} t={relay} official={x.l.check} />}
          </div>
        )}
      </li>
    );
  };
  // The list's heading, with how far along it is: the words, and one part of the meter for each line.
  const listHead = (all: Item[], meter = true) => {
    const count = all.filter((x) => isDone(x.id)).length;
    const counted = all.length > 0 && (!shared || theirs.length > 0); // a link without ticks says nothing about progress
    return (
      <>
        <div className="flex flex-wrap items-end justify-between gap-x-3">
          <h2 id="plan-steps" className="text-2xl font-bold">
            {P.readyTitle}
          </h2>
          {counted && <p className="text-[0.9375rem] font-semibold text-muted">{P.barProgress.replace("{done}", String(count)).replace("{total}", String(all.length))}</p>}
        </div>
        {counted && meter && (
          <div aria-hidden="true" className="meter mt-2.5">
            {all.map((x, i) => (
              <i key={x.id} data-on={i < count ? "" : undefined} />
            ))}
          </div>
        )}
      </>
    );
  };
  const nextOf = (all: Item[]) => (shared ? undefined : all.find((x) => !saved.done[x.id])?.id);
  const known = (ids: string[]) => ids.flatMap((id) => actions.filter((a) => a.id === id));
  const stepItem = (a: PlanAction, endsOn?: string, help: Helpdesk[] = []): Item => ({ id: a.id, group: groupOfStep(a.id), a, endsOn, help });

  if (at === "plan_loading") {
    return (
      <div data-flow={at} aria-busy="true">
        {title}
        {strip}
        {skeleton}
        <p role="status" className="sr-only">
          {P.loading}
        </p>
      </div>
    );
  }

  if (at === "plan_error" || !plan) {
    const mine = shared ? [] : known(saved.plan?.actions ?? []).map((a) => stepItem(a));
    return (
      <div data-flow={at}>
        {title}
        {strip}
        {sharedBar}
        <p role="alert" className="mt-6 rounded-2xl bg-warn-bg p-4 font-semibold text-warn">
          {P.error}
        </p>
        <button type="button" onClick={() => send({ type: "RETRY" })} className={`mt-4 ${solid}`}>
          {P.retry}
        </button>
        {mine.length > 0 && (
          <section aria-labelledby="plan-steps" className="mt-8" data-steps>
            <p className="mb-6">{P.savedSteps}</p>
            {listHead(mine)}
            <ol className="mt-4 space-y-3">{mine.map((x) => line(x, x.id === nextOf(mine)))}</ol>
          </section>
        )}
      </div>
    );
  }

  // plan_ready
  // The listed rate is called "the EU's normal duty" only where we know it is one. On a quota line it can be
  // the rate paid beyond the quota (every steel line lists 50), so it is left out until that is checked by hand.
  const showsDuty = (x?: Insight) => !!x && x.duty.outcome !== "already_zero" && x.duty.outcome !== "no_line" && x.duty.outcome !== "quota";
  const insight = (x: Insight, lead: boolean) => {
    const m = x.market;
    const d = x.duty;
    // In the lead insight the two figures are the largest thing in the product: each is a line of its own
    // (globals.css: .num), whatever the word order of the sentence around them.
    const big = (v: string) => <strong className={lead ? "num" : "font-bold text-accent"}>{v}</strong>;
    const share = `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(m?.share_pct ?? 0)}%`;
    const head = !m ? P.insight.headlineNone : fill(m.from_india >= 1e6 ? P.insight.headline : P.insight.headlineLow, { all: big(euros(m.from_all, locale, t.money)), share: big(share) });
    const duty = d.listed_min !== null && d.listed_max !== null ? dutyRange(d.listed_min, d.listed_max, locale) : d.listed_text;
    const says = [
      !showsDuty(x) ? "" : duty ? P.insight.listed.replace("{duty}", duty) : P.insight.listedVaries,
      (P.insight.outcome[d.outcome] ?? "").replace("{n}", String(d.free_year)),
      d.outcome === "staged" && d.day_one > 0 ? P.insight.someDayOne : "",
      d.some_other ? P.insight.someOther : "",
    ].filter(Boolean);
    const source = m && (
      <p className={lead ? "mt-3 px-1 text-[0.8125rem] leading-normal text-muted" : "mt-3 text-sm text-muted"}>
        {P.insight.caption.replace("{year}", String(m.year)).replace("{date}", date(m.read_on))} {credit?.text}{" "}
        {lead && credit?.page && (
          <a href={credit.page} target="_blank" rel="noopener noreferrer" className="underline underline-offset-2">
            {credit.name}
          </a>
        )}
      </p>
    );
    if (!lead)
      return (
        <>
          <h4 className="mt-1 font-semibold">{head}</h4>
          <p className="mt-1">{says.join(" ")}</p>
          {source}
        </>
      );
    return (
      <>
        <div className="insight">
          {/* the route in the corner: from India, the dot, to Europe, the ring */}
          <svg aria-hidden="true" viewBox="0 0 92 50" className="insight-arc">
            <path d="M12 40C22 16 48 8 76 10" fill="none" stroke="rgb(255 255 255 / 0.55)" strokeWidth="2.5" strokeLinecap="round" strokeDasharray="0.01 7" />
            <circle cx="8" cy="43" r="5" fill="var(--num)" />
            <circle cx="83" cy="10" r="5" fill="none" stroke="#fff" strokeWidth="2.5" />
          </svg>
          <h2 className="insight-say">{head}</h2>
          {/* India's share, drawn: only where there is a share to speak of */}
          {m && m.from_india >= 1e6 && (
            <span aria-hidden="true" className="share-bar">
              <i style={{ width: `${Math.min(100, Math.max(0, m.share_pct))}%` }} />
            </span>
          )}
          {says.length > 0 && <p className="insight-duty">{says.join(" ")}</p>}
        </div>
        {source}
      </>
    );
  };
  // "The duty shown is the EU's normal rate" is said only when a duty is shown
  const caveats = plan.caveats.filter((id) => P.caveat[id] && (id !== "normal_rate" || showsDuty(plan.insights[0])));
  const others = plan.insights.slice(1);
  const nameOf = (hs6: string) => plan.products.find((p) => p.hs6 === hs6)?.name || draft.products.find((p) => p.hs6 === hs6)?.name || spaced(hs6);
  const cards = plan.schemes.flatMap((s) => schemes.filter((x) => x.slug === s.slug).map((x) => ({ ...x, status: s.status })));

  // The list: every step and every licence of this plan, each in its part, in the order a business meets them.
  // A helpdesk sits on the step of the scheme it answers for; one with no such step, on that scheme's card below.
  const onStep = (h: Helpdesk) => plan.actions.find((a) => a.scheme && h.schemes.includes(a.scheme))?.id;
  const stepItems = plan.actions.flatMap((a) => known([a.id]).map((k) => stepItem(k, a.ends_on, plan.help.filter((h) => onStep(h) === a.id))));
  const found = plan.licences; // null: an API that does not know about licences, which says nothing either way
  const matched = (found ?? []).flatMap((f) => licences.filter((c) => c.id === f.id).map((l) => ({ l, hs6: f.hs6, some: f.some })));
  const needItems = matched
    .filter((r) => r.l.need !== "policy")
    .map((r): Item => ({ id: r.l.id, group: groupOfLicence(r.l.id, r.l.need), l: r.l, many: plan.products.length > 1 ? r.hs6.map(nameOf).join(", ") : "", partly: r.some.length > 0, help: [] }));
  // a step the export rule itself sets (the export authorisation) comes before the other licences
  const ruled = (x: Item) => (x.l && licences.find((c) => c.id === x.id)?.when ? 0 : 1);
  const parts = GROUPS.map((g) => ({ g, items: [...stepItems, ...[...needItems].sort((a, b) => ruled(a) - ruled(b))].filter((x) => x.group === g) }));
  const all = parts.flatMap((p) => p.items);
  const next = nextOf(all);
  // The parts that have something to show, and the one being worked on: the first with a line not yet ticked.
  const shown = parts
    .map((p) => ({ ...p, own: p.g === "business" && !shared, product: p.g === "product" && !!found && plan.products.length > 0, europe: p.g === "europe" && deals.length > 0 }))
    .filter((p) => p.items.length > 0 || p.own || p.product || p.europe);
  const counted = !shared || theirs.length > 0; // a link without ticks says nothing about progress
  // When every line is ticked there is no current part. A list with no lines at all opens its first part.
  const current = (shown.find((p) => p.items.some((x) => !isDone(x.id))) ?? (all.length ? undefined : shown[0]))?.g;
  partNow.current = current;
  const isOpen = (g: Group) => opened[g] ?? g === current;
  const goTo = (g: Group) => {
    setOpened((o) => ({ ...o, [g]: true }));
    requestAnimationFrame(() => document.getElementById(`plan-part-${g}`)?.scrollIntoView({ behavior: "smooth", block: "start" }));
  };
  // What is known about the export of each product, reconciled into one position when it was loaded
  // (catalog.export_position). The box above the list, the line in "Prepare your product" and the
  // "nothing of its own" sentence all read it, so they cannot say different things.
  const codes = plan.products.map((p) => p.hs6);
  const placed = (found ? plan.export : null) ?? [];
  const quiet_ = calm(placed);
  const plain = plainProducts(codes, found, found ? plan.export : null, (id) => licences.some((c) => c.id === id));
  // the label of a position or of one fact; nothing for a fact that is not about permission
  const policy = (status: string | undefined) => (status === "mixed" ? needs.status.varies : needs.status[status as keyof typeof needs.status]);
  const tone = (status: string | undefined) => (status === "free" ? "bg-ok-bg text-ok" : status === "free_with_conditions" ? "bg-soft text-ink" : "bg-warn-bg text-warn");
  // what a position comes to, in a few words
  const stand = (p: ExportPosition) => (p.status ? policy(p.status === "varies" ? "mixed" : p.status) : needs.unread);
  // The export rule of one product, as the first thing in "Prepare your product": what it is, what to do, and,
  // in small print, where the reader can check it at the source.
  const rule = (p: ExportPosition) => {
    const decides = p.facts.findIndex((x) => x.scope === "all" && !!x.status && x.status !== "other");
    const source = (f: ExportFact) => (f.kind === "notice" ? (f.number ? needs.notice.replace("{date}", date(f.date)).replace("{number}", f.number) : date(f.date)) : f.title);
    return (
      <section key={p.hs6} aria-label={needs.ruleHead} className="card mt-3 px-4 py-3 text-[0.9375rem]" data-rule={p.hs6} data-needs-position={p.status || "none"}>
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="font-bold">{placed.length > 1 ? nameOf(p.hs6) : needs.ruleHead}</span>
          {p.status && <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${tone(p.status)}`}>{stand(p)}</span>}
        </p>
        <ul className="mt-2 space-y-3">
          {p.facts.map((f, i) => {
            const row = f.kind === "rule" ? licences.find((c) => c.id === f.licence) : undefined;
            // A fact about some kinds carries its own label and names them, so nobody takes it for the whole product.
            // The fact that decides needs none: its label is the one above. A wider fact beside it is background.
            const label = f.scope === "some" || (decides < 0 && i === 0) ? policy(f.status) : "";
            return (
              <li key={f.kind + f.licence + f.number + f.date} data-fact={f.kind} data-fact-status={f.status} data-fact-scope={f.scope}>
                {(label || (f.scope === "some" && f.goods.length > 0)) && (
                  <p className="mb-1 flex flex-wrap items-center gap-x-2 gap-y-1">
                    {label && <span className={`rounded-full px-2.5 py-0.5 text-sm font-semibold ${tone(f.status)}`}>{label}</span>}
                    {f.scope === "some" && f.goods.length > 0 && <span className="text-sm font-semibold">{needs.onlyFor.replace("{goods}", f.goods.join(", "))}</span>}
                  </p>
                )}
                <p>{row?.text || f.says}</p>
                {f.do.length > 0 && (
                  <div className="mt-1.5" data-fact-do>
                    <p className="font-semibold">{needs.toDo}</p>
                    <ul className="list-disc space-y-0.5 pl-5">
                      {f.do.map((d) => (
                        <li key={d}>{d}</li>
                      ))}
                    </ul>
                  </div>
                )}
                {f.url && source(f) && (
                  <p className="mt-1 text-[0.8125rem] leading-snug text-muted" data-fact-source>
                    {needs.verify}{" "}
                    <OutLink href={f.url} cta={f.kind === "notice" ? "need_notice" : "need_link"} className="underline underline-offset-2">
                      {source(f)}
                    </OutLink>
                    {f.look && ` · ${f.look}`}
                  </p>
                )}
              </li>
            );
          })}
        </ul>
        {p.pending.length > 0 && (
          // Notices nobody has read yet: the one place the reader is still asked to read one.
          <div className={p.facts.length > 0 ? "mt-3 border-t border-line pt-2" : "mt-2"} data-pending>
            <p>{needs.noticesLead}</p>
            <ul className="mt-1 space-y-2">
              {p.pending.map((f) => (
                <li key={f.number + f.date}>
                  <span className="font-semibold">{f.title}</span>{" "}
                  <span className="text-[0.8125rem] text-muted">
                    <OutLink href={f.url} cta="need_notice" className="underline underline-offset-2">
                      {source(f)}
                    </OutLink>
                  </span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>
    );
  };
  const cardDesk = (slug: string) => plan.help.filter((h) => !onStep(h) && h.schemes[0] === slug);

  return (
    <div data-flow={at}>
      {title}
      {strip}
      {sharedBar}

      {plan.insights[0] && (
        <section className="mt-4" data-insight={plan.insights[0].hs6}>
          {insight(plan.insights[0], true)}
        </section>
      )}

      {caveats.length > 0 && (
        <section aria-labelledby="plan-catch" className="mt-7 rounded-2xl rounded-l-md border-l-[5px] border-warn bg-soft p-5 pl-4" data-catch>
          <h2 id="plan-catch" className="flex items-center gap-2 text-xl font-bold">
            {icon("M12 4l9 15.5H3L12 4zM12 10v4.5M12 17.3v.2", "size-[1.375rem] shrink-0 text-warn")}
            {P.catchTitle}
          </h2>
          <ul className="mt-3 list-disc space-y-2 pl-5 marker:text-warn">
            {caveats.map((id) => (
              <li key={id}>{P.caveat[id]}</li>
            ))}
          </ul>
        </section>
      )}

      {/* A rule that limits the export is said once, in a line, here; what it is and what to do about it is the first thing in "Prepare your product". */}
      {!quiet_ && (
        <section aria-label={needs.ruleHead} className="card mt-7 border-warn/45 px-4 py-3" data-stop="stop">
          <ul className="space-y-1">
            {placed
              .filter((p) => !calm([p]))
              .map((p) => (
                <li key={p.hs6} className="flex items-start gap-2 font-semibold text-warn" data-position={p.hs6} data-position-status={p.status || "none"}>
                  {icon("M12 3.5l8.5 8.5-8.5 8.5L3.5 12 12 3.5zM12 8.5v4.5M12 15.8v.2", "mt-0.5 size-5 shrink-0")}
                  <span>{placed.length > 1 ? `${nameOf(p.hs6)}: ${stand(p)}` : P.ruleLine.replace("{label}", stand(p))}</span>
                </li>
              ))}
          </ul>
          <button type="button" onClick={() => goTo("product")} data-cta="plan_rule_see" className={quiet}>
            {P.ruleSee}
          </button>
        </section>
      )}

      <section aria-labelledby="plan-steps" className="mt-10" data-steps>
        {listHead(all, false)}
        {/* On a plan from a link the tick boxes are off. Said here, beside them, with the way to turn them on. */}
        {shared && (
          <p className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 rounded-xl bg-soft px-4 py-2" data-shared-ticks>
            <span className="font-semibold">{P.sharedNote}</span>
            <button type="button" onClick={() => send({ type: "ADOPT", on: today() })} data-cta="plan_adopt_list" className={quiet}>
              {P.adopt}
            </button>
          </p>
        )}

        {/* The whole job on one screen, before any of it: one plain sentence for each part. */}
        <div className="card mt-4 px-4 py-3" data-overview>
          <p className="text-[0.9375rem] text-muted">{P.overviewLead}</p>
          <ol className="mt-1 divide-y divide-line">
            {shown.map((p, n) => {
              const left = p.items.filter((x) => !isDone(x.id)).length;
              return (
                <li key={p.g}>
                  <button type="button" onClick={() => goTo(p.g)} className="press group -mx-2 flex min-h-11 w-[calc(100%+1rem)] cursor-pointer items-center gap-3 rounded-xl px-2 py-2.5 text-left hover:bg-soft" data-overview-part={p.g}>
                    <span aria-hidden="true" className={`flex size-7 shrink-0 items-center justify-center rounded-full text-sm font-bold ${p.items.length > 0 && left === 0 ? "bg-ok-bg text-ok" : "bg-tint text-tint-ink"}`}>
                      {p.items.length > 0 && left === 0 ? icon("M5 12.5l4.5 4.5L19 7.5", "size-4") : n + 1}
                    </span>
                    <span className="min-w-0 grow">
                      <span className="block font-semibold text-accent group-hover:underline group-hover:underline-offset-4">{P.part[p.g]}</span>
                      <span className="block text-sm text-muted">{P.partLead[p.g]}</span>
                    </span>
                    {p.items.length > 0 && counted && (
                      <span className={`shrink-0 text-sm font-semibold max-sm:hidden ${left === 0 ? "text-ok" : "text-muted"}`}>{left === 0 ? P.done : P.toDo.replace("{n}", String(left))}</span>
                    )}
                    {icon("M9 6l6 6-6 6", "size-5 shrink-0 text-accent")}
                  </button>
                </li>
              );
            })}
          </ol>
        </div>

        {/* The route: one stop for each part. The part being worked on also shows a small stop for each of its lines. */}
        {all.length > 0 && (
          <div className="sticky top-0 z-10 -mx-5 mt-6 border-b border-line bg-bg px-5 py-2.5" data-route={current ?? "done"}>
            {current ? (
              <p className="text-sm font-semibold">
                <span className="text-muted">{P.partOf.replace("{n}", String(shown.findIndex((p) => p.g === current) + 1)).replace("{total}", String(shown.length))}</span> {P.part[current]}
              </p>
            ) : (
              <p className="text-sm font-semibold text-ok">{P.barProgress.replace("{done}", String(all.length)).replace("{total}", String(all.length))}</p>
            )}
            <div aria-hidden="true" className="mt-2 flex items-center gap-1.5">
              {shown.map((p, n) => {
                const at = current ? shown.findIndex((q) => q.g === current) : shown.length;
                return (
                  <Fragment key={p.g}>
                    <i className={`size-3 shrink-0 rounded-full transition-colors duration-300 ${n < at ? "bg-ok" : n === at ? "bg-accent ring-4 ring-tint" : "bg-line"}`} data-stop-of={p.g} />
                    {n === at
                      ? p.items.map((x) => <i key={x.id} className={`h-1.5 min-w-2 flex-1 rounded-full transition-colors duration-300 ${isDone(x.id) ? "bg-ok" : "bg-line"}`} data-mini={x.id} />)
                      : n < shown.length - 1 && <i className={`h-0.5 shrink-0 ${current ? "w-3" : "flex-1"} ${n < at ? "bg-ok" : "bg-line"}`} />}
                  </Fragment>
                );
              })}
            </div>
          </div>
        )}

        {shown.map(({ g, items, own, product, europe }) => {
          const open = isOpen(g);
          const done = items.filter((x) => isDone(x.id)).length;
          return (
            <section key={g} aria-labelledby={`plan-part-${g}`} className="mt-7" data-part={g} data-open={open ? "" : undefined}>
              <h3 id={`plan-part-${g}`} className="scroll-mt-20 text-xl font-bold">
                <button type="button" aria-expanded={open} aria-controls={`plan-part-${g}-body`} onClick={() => setOpened((o) => ({ ...o, [g]: !open }))} className="press -mx-2 flex min-h-11 w-[calc(100%+1rem)] cursor-pointer items-center justify-between gap-3 rounded-xl px-2 text-left" data-part-toggle>
                  <span>{P.part[g]}</span>
                  <span className="flex shrink-0 items-center gap-2 text-sm font-semibold text-muted">
                    {items.length > 0 && counted && <span className={done === items.length ? "text-ok" : ""}>{done === items.length ? P.done : P.toDo.replace("{n}", String(items.length - done))}</span>}
                    {icon(open ? "M6 15l6-6 6 6" : "M6 9l6 6 6-6", "size-5 text-accent")}
                  </span>
                </button>
              </h3>
              <div id={`plan-part-${g}-body`} hidden={!open}>
              <p className="text-[0.9375rem] text-muted">{P.partLead[g]}</p>
              {europe && (
                // Where each deal stands, as published: the ones in force first.
                <div className="card mt-3 px-4 py-3" data-deals-now>
                  <h4 className="text-[0.9375rem] font-bold">{P.dealsNow}</h4>
                  <ul className="mt-1 divide-y divide-line">
                    {[...deals.filter((d) => d.status === "in_force"), ...deals.filter((d) => d.status !== "in_force")].map((d) => (
                      <li key={d.slug} data-deal={d.slug} data-deal-status={d.status}>
                        <Link href={`/${lang}/deals/${d.slug}/`} data-cta="plan_deal" className="press -mx-2 flex min-h-11 items-center justify-between gap-3 rounded-xl px-2 py-2">
                          <span className="min-w-0">
                            <span className="block font-semibold text-accent underline underline-offset-4">{d.title}</span>
                            <span className={`block text-sm ${d.status === "in_force" ? "font-semibold text-ok" : "text-muted"}`}>{dealStatus(d)}</span>
                          </span>
                          {icon("M9 6l6 6-6 6", "size-5 shrink-0 text-accent")}
                        </Link>
                      </li>
                    ))}
                  </ul>
                  {deals[0].checked && <p className="mt-1 text-sm text-muted">{P.checked.replace("{date}", deals[0].checked)}</p>}
                </div>
              )}
              {product && placed.map(rule)}
              {items.length > 0 && <ol className="mt-3 space-y-3">{items.map((x) => line(x, x.id === next))}</ol>}
              {product && (
                <div className="mt-3 text-[0.9375rem]" data-needs-foot>
                  {plain.length > 0 && <p data-needs-none>{needs.none.replace("{products}", plain.map(nameOf).join(", "))}</p>}
                  <p>{outside(DGFT_POLICY, needs.confirm, "need_policy")}</p>
                  <p className="text-sm text-muted">{needs.note}</p>
                </div>
              )}
              {own && (
                <>
                  <BusinessForm lang={lang} t={form} />
                  <IecCheck lang={lang} locale={locale} t={iec} place="prompt" />
                  <section aria-labelledby="udyam-check" className="card mt-3 p-5">
                    <h4 id="udyam-check" className="text-lg font-bold">
                      {relay.udyam.title}
                    </h4>
                    <p className="mt-2">{relay.udyam.lead}</p>
                    <RelayCheck kind="udyam" t={relay} official={{ label: relay.udyam.openSite, url: UDYAM_SITE }} />
                  </section>
                </>
              )}
              </div>
            </section>
          );
        })}
      </section>
      {shareBox}

      <section aria-labelledby="plan-more" className="mt-10" data-more>
        <h2 id="plan-more" className="text-2xl font-bold">
          {P.moreTitle}
        </h2>

        {others.length > 0 && (
          <>
            <h3 className="mt-5 text-lg font-bold">{P.otherProducts}</h3>
            <ul className="mt-3 space-y-3">
              {others.map((x) => (
                <li key={x.id} className="card p-4" data-insight={x.hs6}>
                  <p className="text-sm text-muted">{nameOf(x.hs6)}</p>
                  {insight(x, false)}
                </li>
              ))}
            </ul>
          </>
        )}

        {cards.length > 0 && (
          <>
            <h3 className="mt-5 text-lg font-bold">{P.schemesTitle}</h3>
            <ul className="mt-3 space-y-3">
              {cards.map((s) => (
                <li key={s.slug}>
                  <Link href={`/${lang}/schemes/${s.slug}/`} onClick={() => track("scheme_opened", { slug: s.slug })} className="press card block p-4 hover:border-accent" data-scheme-card={s.slug}>
                    <span className="flex items-center justify-between gap-3">
                      <StatusBadge status={s.status} label={t.status[s.status]} />
                      {icon("M9 6l6 6-6 6", "size-5 shrink-0 text-accent")}
                    </span>
                    <h4 className="mt-2 text-lg font-semibold">{s.name}</h4>
                    <p className="mt-1 line-clamp-3 text-muted">{s.summary}</p>
                    {s.needs && (
                      <p className="mt-2.5 border-t border-line pt-2.5 text-[0.9375rem]">
                        <span className="font-semibold">{t.appliesIf}</span> {s.needs}
                      </p>
                    )}
                  </Link>
                  {cardDesk(s.slug).map((h) => (
                    <div key={h.phone + h.email} className="mt-2 px-1" data-help>
                      <p className="mb-2 text-sm text-muted">{P.helpAsk.replace("{name}", h.name)}</p>
                      {desk(h)}
                    </div>
                  ))}
                </li>
              ))}
            </ul>
          </>
        )}

        {first && (
          <Link href={`/${lang}/deals/eu/gains/?q=${first.hs6}`} data-cta="plan_working" className={`mt-4 ${quiet}`}>
            {P.working}
          </Link>
        )}

      </section>

      {footer(date(plan.as_of), plan.deal)}
      <LeaveDialog t={needs} />
    </div>
  );
}
