"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Dictionary } from "@/dictionaries/en";
import { track } from "@/lib/track";

// One row of the list: [code, description, unit, rate as printed, cap or null]
type Row = [string, string, string, string, number | null];
const LIMIT = 40;
const isOther = (d: string) => /^others?\.?$/i.test(d.trim());

export default function ProductSearch({
  src,
  id,
  count,
  locale,
  t,
  garmentsHref,
}: {
  src: string;
  id: string;
  count: number;
  locale: string;
  t: Dictionary["lookup"];
  /** Link to the scheme that covers garments (codes 61 to 63), when this list does not. */
  garmentsHref?: string;
}) {
  const [rows, setRows] = useState<Row[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [q, setQ] = useState("");
  const sent = useRef({ searched: false, empty: false });

  // `?q=` in the address fills the box, so a plan step can link straight to the owner's product code.
  useEffect(() => {
    const first = new URLSearchParams(location.search).get("q");
    if (first) setQ(first.slice(0, 60));
  }, []);

  useEffect(() => {
    let live = true;
    setFailed(false);
    fetch(src)
      .then((r) => (r.ok ? r.json() : Promise.reject()))
      .then((d) => live && setRows(d.rows as Row[]))
      .catch(() => live && setFailed(true));
    return () => {
      live = false;
    };
  }, [src, attempt]);

  // Lower-cased descriptions, and for each 4-digit group the named products in it,
  // so that a bare "Other" row can say what it is "other" than.
  const index = useMemo(() => {
    if (!rows) return null;
    const groups = new Map<string, string[]>();
    for (const r of rows) {
      if (isOther(r[1])) continue;
      const g = groups.get(r[0].slice(0, 4)) ?? [];
      if (g.length < 3) g.push(r[1].length > 48 ? r[1].slice(0, 46) + "…" : r[1]);
      groups.set(r[0].slice(0, 4), g);
    }
    return { lower: rows.map((r) => r[1].toLowerCase()), groups };
  }, [rows]);

  const query = q.trim().toLowerCase();
  const found = useMemo(() => {
    if (!rows || !index || query.length < 2) return null;
    const digits = query.replace(/[\s.]/g, "");
    if (/^\d+$/.test(digits)) return rows.filter((r) => r[0].startsWith(digits));
    const words = query.split(/\s+/).filter(Boolean);
    return rows.filter((_, i) => words.every((w) => index.lower[i].includes(w)));
  }, [rows, index, query]);

  // Usage signals only: that a search happened, and that one came back empty. Never what was typed.
  useEffect(() => {
    if (!found) return;
    const timer = setTimeout(() => {
      if (!sent.current.searched) {
        sent.current.searched = true;
        track("lookup_searched", { id });
      }
      if (found.length === 0 && !sent.current.empty) {
        sent.current.empty = true;
        track("lookup_empty", { id });
      }
    }, 1500);
    return () => clearTimeout(timer);
  }, [found, id]);

  const num = (n: number) => new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(n);
  const unit = (u: string) => t.units[u.toLowerCase()] ?? u;
  const code = (c: string) => `${c.slice(0, 4)} ${c.slice(4, 6)} ${c.slice(6)}`;

  return (
    <div className="mt-6">
      <label htmlFor="product-q" className="block font-semibold">
        {t.searchLabel}
      </label>
      <input
        id="product-q"
        type="search"
        value={q}
        onChange={(e) => setQ(e.target.value)}
        placeholder={t.placeholder}
        autoComplete="off"
        enterKeyHint="search"
        className="mt-2 min-h-14 w-full rounded-2xl border-2 border-line bg-surface px-4 text-lg text-ink placeholder:text-muted focus:border-accent focus:outline-none"
      />

      <div aria-live="polite" className="mt-4 min-h-24">
        {failed ? (
          <p>
            {t.failed}{" "}
            <button type="button" onClick={() => setAttempt((n) => n + 1)} className="min-h-12 font-semibold text-accent underline underline-offset-4">
              {t.retry}
            </button>
          </p>
        ) : !rows ? (
          <p className="text-muted">{t.loading}</p>
        ) : !found ? (
          <p className="text-muted">
            {num(count)} {t.start}
          </p>
        ) : found.length === 0 ? (
          <div className="rounded-2xl bg-soft p-4">
            {garmentsHref && /^6[123]/.test(query.replace(/[\s.]/g, "")) ? (
              <>
                <p className="font-semibold">{t.garments}</p>
                <Link href={garmentsHref} className="mt-1 inline-flex min-h-12 items-center font-semibold text-accent underline underline-offset-4">
                  {t.garmentsLink}
                </Link>
              </>
            ) : (
              <>
                <p className="font-semibold">{t.none}</p>
                <p className="mt-2">{t.noneHelp}</p>
              </>
            )}
          </div>
        ) : (
          <>
            <p className="text-muted">
              {found.length > LIMIT ? `${t.showing} ${LIMIT} ${t.of} ${num(found.length)} ${t.narrow}` : `${num(found.length)} ${t.matches}`}
            </p>
            <ul className="mt-3 space-y-3">
              {found.slice(0, LIMIT).map((r) => {
                const [c, d, u, rate, cap] = r;
                const pct = rate.endsWith("%") ? parseFloat(rate) : null;
                const fixed = rate.startsWith("Rs");
                const group = isOther(d) ? index?.groups.get(c.slice(0, 4)) : null;
                return (
                  <li key={c} className="rounded-2xl border border-line bg-surface p-4">
                    <p className="font-semibold">{d}</p>
                    {group && group.length > 0 && (
                      <p className="mt-1 text-base text-muted">
                        {t.otherIn} {group.join("; ")}
                      </p>
                    )}
                    <p className="mt-1 text-base text-muted">
                      {t.code}: <span className="font-mono tracking-wide text-ink">{code(c)}</span>
                    </p>
                    <p className="mt-2 text-lg font-bold text-ok">
                      {pct === 0 || rate === "NIL"
                        ? t.noRefund
                        : fixed
                          ? `${t.refund}: ${rate} ${t.per} ${unit(u)}`
                          : `${t.refund}: ${rate} ${t.ofValue}`}
                      {cap !== null && (
                        <span className="font-normal text-ink">
                          , {t.upTo} Rs {num(cap)} {t.per} {unit(u)}
                        </span>
                      )}
                    </p>
                    {pct !== null && pct > 0 && (
                      <p className="mt-1 text-base text-muted">
                        {t.example} Rs {num(pct * 1000)}
                      </p>
                    )}
                  </li>
                );
              })}
            </ul>
          </>
        )}
      </div>
    </div>
  );
}
