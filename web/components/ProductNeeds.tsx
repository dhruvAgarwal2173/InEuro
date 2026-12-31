"use client";

import type { Licence } from "@/lib/catalog";
import type { PlanResponse } from "@/lib/planApi";
import { readProfile, setProfile, useProfile } from "@/lib/profile";
import RelayCheck, { type RelayKind, type RelayText } from "@/components/RelayCheck";

export interface NeedsText {
  title: string;
  lead: string;
  tag: Record<Licence["need"], string>;
  issuedBy: string;
  forProducts: string;
  have: string;
  inHand: string;
  newTab: string;
  readOn: string;
  none: string;
  noticesTitle: string;
  noticesLead: string;
  notice: string;
  readNotice: string;
  confirm: string;
  note: string;
}

/** What the plan page hands over of the licences catalogue. */
export type NeedsLicence = Pick<Licence, "id" | "need" | "name" | "body" | "text" | "link" | "check" | "relay" | "checked">;

// DGFT's own page for the export policy of a tariff code. Opened in a new tab; nothing is read from it here.
const POLICY = "https://www.dgft.gov.in/CP/?opt=itchs-import-export";

// The licences whose official lookup this page can run itself (the catalogue's `relay`).
const relays: RelayKind[] = ["drug-licence"];

const quiet = "inline-flex min-h-11 items-center font-semibold text-accent underline underline-offset-4";
const tagTone: Record<Licence["need"], string> = {
  law: "bg-tint text-tint-ink",
  buyer: "bg-soft text-ink",
  benefits: "bg-soft text-muted",
  policy: "bg-warn-bg text-warn",
};

// What the plan's products need before they can be exported, beyond the IEC: the licences the
// server matched to them (ids; the wording is the published catalogue's), the notices DGFT
// published about their export policy, and a tick for each licence the owner already holds.
// The ticks are kept on the device (lib/profile.ts, `held`). A licence the catalogue marks with
// `relay` can be looked up on its official site from here (RelayCheck); that number is not kept.
export default function ProductNeeds({
  t,
  relay,
  catalogue,
  found,
  notices,
  products,
  nameOf,
  date,
  shared,
}: {
  t: NeedsText;
  relay: RelayText;
  catalogue: NeedsLicence[];
  found: PlanResponse["licences"];
  notices: PlanResponse["notices"];
  /** the plan's products, six digits each */
  products: string[];
  nameOf: (hs6: string) => string;
  date: (iso: string) => string;
  /** a plan opened from a link: shown without ticks */
  shared: boolean;
}) {
  const held = useProfile().held ?? {};
  // An API that does not know about licences says nothing either way: show no section at all.
  if (!found) return null;
  const rows = found.flatMap((f) => {
    const l = catalogue.find((c) => c.id === f.id);
    return l ? [{ l, hs6: f.hs6 }] : [];
  });
  if (products.length === 0) return null;
  const names = (hs6: string[]) => hs6.map(nameOf).join(", ");
  // products with nothing of their own to get: no row that the law or Europe asks for
  // Decided from the server's answer, not from the rows this build can word: a licence the server
  // names and this build's catalogue lacks must never turn into "nothing needed".
  const covered = new Set(found.filter((f) => f.need !== "benefits").flatMap((f) => f.hs6));
  const complete = found.every((f) => catalogue.some((c) => c.id === f.id));
  const plain = complete ? products.filter((p) => !covered.has(p)) : [];
  const tickable = rows.filter((r) => r.l.need !== "policy");
  const tick = (id: string, on: boolean) => {
    const now = { ...(readProfile().held ?? {}) };
    if (on) now[id] = new Date().toLocaleDateString("en-CA"); // the day here, not in UTC
    else delete now[id];
    setProfile({ held: Object.keys(now).length ? now : undefined });
  };
  const out = (href: string, label: string, cta: string) => (
    <a href={href} target="_blank" rel="noopener noreferrer" className={quiet} data-cta={cta}>
      <span>
        {label} <span className="font-normal text-muted">{t.newTab}</span>
      </span>
    </a>
  );

  return (
    <section aria-labelledby="plan-needs" className="mt-10" data-needs>
      <div className="flex flex-wrap items-end justify-between gap-x-3">
        <h2 id="plan-needs" className="text-2xl font-bold">
          {t.title}
        </h2>
        {!shared && tickable.length > 0 && (
          <p className="text-[0.9375rem] font-semibold text-muted" data-needs-progress>
            {t.inHand.replace("{done}", String(tickable.filter((r) => held[r.l.id]).length)).replace("{total}", String(tickable.length))}
          </p>
        )}
      </div>
      <p className="mt-2">{t.lead}</p>

      {rows.length > 0 && (
        <ul className="mt-4 space-y-3">
          {rows.map(({ l, hs6 }) => (
            <li key={l.id} className={`card p-4 ${l.need === "policy" ? "border-l-[5px] border-l-warn" : ""}`} data-need={l.id} data-need-kind={l.need}>
              <p className={`inline-block rounded-full px-2.5 py-0.5 text-sm font-semibold ${tagTone[l.need]}`}>{t.tag[l.need]}</p>
              <h3 className="mt-2 text-lg font-bold">{l.name}</h3>
              {(l.body || products.length > 1) && (
                <p className="mt-0.5 text-sm text-muted">
                  {[l.body && t.issuedBy.replace("{body}", l.body), products.length > 1 && t.forProducts.replace("{products}", names(hs6))].filter(Boolean).join(" · ")}
                </p>
              )}
              <p className="mt-2">{l.text}</p>
              {l.checked && <p className="mt-1 text-sm text-muted">{t.readOn.replace("{date}", l.checked)}</p>}
              <p className="mt-1 flex flex-col items-start">
                {out(l.link.url, l.link.label, "need_link")}
                {l.check && out(l.check.url, l.check.label, "need_check")}
              </p>
              {!shared && l.check && relays.includes(l.relay as RelayKind) && <RelayCheck kind={l.relay as RelayKind} t={relay} official={l.check} />}
              {!shared && l.need !== "policy" && (
                <label className="mt-2 flex min-h-11 w-fit cursor-pointer items-center gap-3 font-semibold">
                  <input type="checkbox" checked={Boolean(held[l.id])} onChange={(e) => tick(l.id, e.target.checked)} className="size-6 accent-[var(--accent)]" data-need-have />
                  {t.have}
                </label>
              )}
            </li>
          ))}
        </ul>
      )}

      {plain.length > 0 && (
        <p className="mt-4" data-needs-none>
          {t.none.replace("{products}", names(plain))}
        </p>
      )}

      {notices.length > 0 && (
        <div className="mt-6 rounded-2xl rounded-l-md border-l-[5px] border-warn bg-soft p-5 pl-4" data-notices>
          <h3 className="text-lg font-bold">{t.noticesTitle}</h3>
          <p className="mt-1">{t.noticesLead}</p>
          <ul className="mt-3 space-y-3">
            {notices.map((n) => (
              <li key={n.date + n.number + n.title}>
                <p className="text-sm text-muted">{n.number ? t.notice.replace("{date}", date(n.date)).replace("{number}", n.number) : date(n.date)}</p>
                <p className="font-semibold">{n.title}</p>
                {out(n.url, t.readNotice, "need_notice")}
              </li>
            ))}
          </ul>
        </div>
      )}

      <p className="mt-3">{out(POLICY, t.confirm, "need_policy")}</p>
      <p className="mt-1 text-sm text-muted">{t.note}</p>
    </section>
  );
}
