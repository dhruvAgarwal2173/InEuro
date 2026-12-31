"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type ReactNode } from "react";
import IecCheck, { type IecText } from "@/components/IecCheck";
import ProductNeeds, { type NeedsLicence, type NeedsText } from "@/components/ProductNeeds";
import RelayCheck, { UDYAM_SITE, type RelayText } from "@/components/RelayCheck";
import StatusBadge from "@/components/StatusBadge";
import BusinessForm, { type FormText } from "@/components/BusinessForm";
import type { Dictionary } from "@/dictionaries/en";
import type { Status } from "@/lib/catalog";
import { dutyRange, euros } from "@/lib/money";
import { base } from "@/lib/paths";
import type { Insight } from "@/lib/planApi";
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

  // One step with its tick box. The tick is saved on this device; a shared plan's boxes are off.
  // `next` is the first step not yet ticked: it alone carries the page's main button.
  const step = (a: PlanAction, endsOn: string | undefined, next: boolean) => {
    const done = shared ? theirs.includes(a.id) : !!saved.done[a.id]; // on a plan from a link: the sender's tick, shown and not changed
    const code = first ? (first.code ?? first.hs6) : "";
    const href = `/${lang}/${a.link.href}/` + (a.link.href === "schemes/rodtep/list" && code ? `?q=${code}` : "");
    return (
      <li
        key={a.id}
        className="card p-4 data-[done]:border-transparent data-[done]:bg-ok-bg data-[done]:shadow-none data-[next]:border-2 data-[next]:border-box-edge data-[next]:p-[15px]"
        data-step={a.id}
        data-done={done ? "" : undefined}
        data-next={next ? "" : undefined}
      >
        <label className={`flex min-h-11 items-start gap-3 ${shared ? "" : "cursor-pointer"}`}>
          <input
            type="checkbox"
            checked={done}
            disabled={shared}
            onChange={(e) => {
              if (e.target.checked) track("step_done", { id: a.id });
              send({ type: "TICK", id: a.id, done: e.target.checked, on: today() });
            }}
            className="tick mt-0.5 size-7 shrink-0"
          />
          <span className="min-w-0">
            <span className="block text-lg font-semibold">{a.title}</span>
            {done && <span className="block text-sm font-semibold text-ok">{P.done}</span>}
          </span>
        </label>
        <div className="pl-10">
          {a.text && <p className="mt-1">{a.text}</p>}
          {endsOn && <p className="mt-1 text-sm text-warn">{P.endsOn.replace("{date}", date(endsOn))}</p>}
          {next ? (
            // as wide as the card's text column and the tick box together
            <Link href={href} data-cta="plan_step" className="btn -ml-10 mt-3 w-[calc(100%+2.5rem)] justify-between text-left">
              {a.link.label}
              {arrow}
            </Link>
          ) : (
            <Link href={href} data-cta="plan_step" className={quiet}>
              {a.link.label}
            </Link>
          )}
        </div>
      </li>
    );
  };
  const known = (ids: string[]) => ids.flatMap((id) => actions.filter((a) => a.id === id));
  const steps = (list: { a: PlanAction; endsOn?: string }[]) => {
    if (list.length === 0) return null;
    const count = list.filter((x) => (shared ? theirs.includes(x.a.id) : saved.done[x.a.id])).length;
    const counted = !shared || theirs.length > 0; // a link without ticks says nothing about progress
    const next = shared ? undefined : list.find((x) => !saved.done[x.a.id])?.a.id;
    return (
      <section aria-labelledby="plan-steps" className="mt-10" data-steps>
        <div className="flex flex-wrap items-end justify-between gap-x-3">
          <h2 id="plan-steps" className="text-2xl font-bold">
            {P.stepsTitle.replace("{n}", String(list.length))}
          </h2>
          {counted && <p className="text-[0.9375rem] font-semibold text-muted">{P.barProgress.replace("{done}", String(count)).replace("{total}", String(list.length))}</p>}
        </div>
        {/* one part for each step; the words beside the heading say the same */}
        {counted && (
          <div aria-hidden="true" className="meter mt-2.5">
            {list.map((x, i) => (
              <i key={x.a.id} data-on={i < count ? "" : undefined} />
            ))}
          </div>
        )}
        <ol className="mt-4 space-y-3">{list.map((x) => step(x.a, x.endsOn, x.a.id === next))}</ol>
      </section>
    );
  };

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
    const mine = shared ? [] : known(saved.plan?.actions ?? []);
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
        {mine.length > 0 && <p className="mt-8">{P.savedSteps}</p>}
        {steps(mine.map((a) => ({ a })))}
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
  const schemeName = (slug: string) => schemes.find((s) => s.slug === slug)?.name ?? "";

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

      {steps(plan.actions.flatMap((a) => known([a.id]).map((k) => ({ a: k, endsOn: a.ends_on }))))}
      {shareBox}

      {plan.help.length > 0 && (
        <section aria-labelledby="plan-help" className="mt-10" data-help>
          <h2 id="plan-help" className="text-2xl font-bold">
            {P.helpTitle}
          </h2>
          <ul className="card mt-4 divide-y divide-line px-4">
            {plan.help.map((h) => {
              const names = h.schemes.map(schemeName).filter(Boolean).join(", ");
              return (
                <li key={h.phone + h.email} className="py-4">
                  <p className="font-semibold">{h.name}</p>
                  <p className="mt-2.5 flex flex-wrap gap-2">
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
                  {names && <p className="mt-2 text-[0.8125rem] text-muted">{P.helpFor.replace("{scheme}", names)}</p>}
                </li>
              );
            })}
          </ul>
        </section>
      )}

      <ProductNeeds t={needs} relay={relay} catalogue={licences} found={plan.licences} notices={plan.notices} products={plan.products.map((p) => p.hs6)} nameOf={nameOf} date={date} shared={shared} />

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
                  <Link href={`/${lang}/schemes/${s.slug}/`} onClick={() => track("scheme_opened", { slug: s.slug })} className="card block p-4 hover:border-accent" data-scheme-card={s.slug}>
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

        {!shared && <BusinessForm lang={lang} t={form} />}
        {!shared && <IecCheck lang={lang} locale={locale} t={iec} place="prompt" />}
        {!shared && (
          <section aria-labelledby="udyam-check" className="card mt-6 p-5">
            <h2 id="udyam-check" className="text-lg font-bold">
              {relay.udyam.title}
            </h2>
            <p className="mt-2">{relay.udyam.lead}</p>
            <RelayCheck kind="udyam" t={relay} official={{ label: relay.udyam.openSite, url: UDYAM_SITE }} />
          </section>
        )}
      </section>

      {footer(date(plan.as_of), plan.deal)}
    </div>
  );
}
