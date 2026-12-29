"use client";

import { plainLabel } from "@/lib/plainLabel";
import { useEffect, useRef, useState } from "react";
import type { Dictionary } from "@/dictionaries/en";
import { apiBase } from "@/lib/api";
import { dutyRange, euros } from "@/lib/money";
import { track } from "@/lib/track";

// What the server sends back (server/internal/catalog/deallookup.go).
interface Line {
  code: string;
  description: string;
  base_rate: string;
  base_pct: number | null;
  outcome: string;
  free_year: number;
}
interface Product {
  hs6: string;
  name: string;
  heading: string;
  from_india: number;
  from_all: number;
  lines: Line[];
}
interface Answer {
  by: "code" | "name" | "words" | "any_word" | "meaning" | "none";
  products: Product[];
}
// The published list, used only when the server cannot be reached: [code, description, rate, %, category, outcome, year]
type Row = [string, string, string, number | null, string, string, number];

const tone: Record<string, string> = { free_now: "text-ok", staged: "text-ok", quota: "text-warn", partial: "text-warn", excluded: "text-off" };

// Look up what a trade deal does to the duty on a product. The words are matched by the server,
// the same way the main search finds products: trade names, then the tariff's own wording.
// `?q=` in the address fills the box, so a search answer can link straight to the owner's product.
export default function TariffSearch({ deal, src, id, count, locale, t }: { deal: string; src: string; id: string; count: number; locale: string; t: Dictionary["gains"] }) {
  const [q, setQ] = useState("");
  const [answer, setAnswer] = useState<Answer | null>(null);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const sent = useRef({ searched: false, empty: false });
  const offline = useRef<{ rows: Row[]; headings: Record<string, string>; trade: Record<string, [number, number]> } | null>(null);

  useEffect(() => {
    const first = new URLSearchParams(location.search).get("q");
    if (first) setQ(first.slice(0, 60));
  }, []);

  const query = q.trim();
  useEffect(() => {
    if (query.length < 2) {
      setAnswer(null);
      setBusy(false);
      return;
    }
    let live = true;
    setBusy(true);
    const timer = setTimeout(async () => {
      let res: Answer | null = null;
      try {
        const r = await fetch(`${apiBase()}/v1/deals/${deal}/lookup?q=${encodeURIComponent(query)}`);
        if (r.ok) res = await r.json();
      } catch {}
      // Without the server: the published list, matched on each line's own words or its code.
      if (!res) {
        try {
          offline.current ??= await (await fetch(src)).json();
          const d = offline.current!;
          const digits = query.replace(/[\s.]/g, "");
          const words = query.toLowerCase().split(/\s+/).filter(Boolean);
          const rows = /^\d+$/.test(digits) ? d.rows.filter((x) => x[0].startsWith(digits.slice(0, 6))) : d.rows.filter((x) => words.every((w) => x[1].toLowerCase().includes(w)));
          const by6 = new Map<string, Product>();
          for (const [code, description, base_rate, base_pct, , outcome, free_year] of rows) {
            const h = code.slice(0, 6);
            if (!by6.has(h) && by6.size >= 12) continue;
            const p = by6.get(h) ?? { hs6: h, name: "", heading: d.headings[h.slice(0, 4)] ?? "", from_all: d.trade[h]?.[0] ?? 0, from_india: d.trade[h]?.[1] ?? 0, lines: [] };
            p.lines.push({ code, description, base_rate, base_pct, outcome, free_year });
            by6.set(h, p);
          }
          res = { by: by6.size ? "words" : "none", products: [...by6.values()] };
        } catch {}
      }
      if (!live) return;
      setFailed(!res);
      setAnswer(res);
      setBusy(false);
    }, 350);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [query, deal, src]);

  // Usage signals only: that a search happened, and that one came back empty. Never what was typed.
  useEffect(() => {
    if (!answer) return;
    if (!sent.current.searched) {
      sent.current.searched = true;
      track("lookup_searched", { id });
    }
    if (answer.products.length === 0 && !sent.current.empty) {
      sent.current.empty = true;
      track("lookup_empty", { id });
    }
  }, [answer, id]);

  const num = (n: number) => new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(n);
  const code = (c: string) => (c.length > 6 ? `${c.slice(0, 4)} ${c.slice(4, 6)} ${c.slice(6)}` : `${c.slice(0, 4)} ${c.slice(4)}`);
  const duty = (l: Line) => (l.base_pct !== null ? `${num(l.base_pct)}%` : l.base_rate);
  const what = (l: Line) => (l.outcome === "free_now" && l.base_pct === 0 ? t.outcome.already : (t.outcome[l.outcome as keyof typeof t.outcome] ?? l.outcome).replace("{n}", String(l.free_year)));
  const colour = (l: Line) => (l.outcome === "free_now" && l.base_pct === 0 ? "text-muted" : (tone[l.outcome] ?? ""));
  // "Other" and "Of cotton" mean nothing alone: such a line is read with the product's name above it.
  const clean = (name: string) => name.replace(/\s*n\.e\.c\.( in (heading|item|chapter)[^;,)]*)?/gi, "").replace(/\s+([;,)])/g, "$1").replace(/[;,\s]+$/, "").trim();

  return (
    <div className="mt-3">
      <label htmlFor="tariff-q" className="block font-semibold">
        {t.searchLabel}
      </label>
      <input
        id="tariff-q"
        type="search"
        value={q}
        onChange={(e) => setQ(e.target.value)}
        placeholder={t.placeholder}
        autoComplete="off"
        enterKeyHint="search"
        className="mt-2 min-h-14 w-full rounded-2xl border-2 border-edge bg-surface px-4 text-lg text-ink placeholder:text-muted focus:border-accent"
      />
      <div aria-live="polite" aria-busy={busy} className="mt-4 min-h-16" data-tariff-results data-by={answer?.by ?? ""}>
        {query.length < 2 ? (
          <p className="text-muted">
            {num(count)} {t.start}
          </p>
        ) : !answer ? (
          <p className="text-muted">{failed ? t.failed : `${t.loading}…`}</p>
        ) : answer.products.length === 0 ? (
          <p className="rounded-2xl bg-soft p-4 font-semibold">{t.none}</p>
        ) : (
          <>
            {(answer.by === "any_word" || answer.by === "meaning") && <p className="rounded-xl bg-soft px-4 py-3">{t.closest}</p>}
            <ul className="mt-3 space-y-3">
              {answer.products.map((p) => {
                const same = p.lines.every((l) => duty(l) === duty(p.lines[0]) && what(l) === what(p.lines[0]));
                const pcts = p.lines.map((l) => l.base_pct).filter((v): v is number => v !== null);
                return (
                  <li key={p.hs6} className="rounded-2xl border border-line bg-surface p-4" data-product={p.hs6}>
                    <p className="font-semibold">{clean(p.name) || p.heading.split(";")[0]}</p>
                    <p className="mt-1 text-base text-muted">
                      {t.code}: <span className="font-mono tracking-wide text-ink">{code(p.hs6)}</span>
                    </p>
                    {same ? (
                      <>
                        <p className="mt-2">
                          {t.dutyToday}: <strong className="font-semibold">{duty(p.lines[0])}</strong>
                        </p>
                        <p className={`text-lg font-bold ${colour(p.lines[0])}`}>{what(p.lines[0])}</p>
                      </>
                    ) : (
                      <>
                        {pcts.length === p.lines.length && (
                          <p className="mt-2">
                            {t.dutyToday}: <strong className="font-semibold">{dutyRange(Math.min(...pcts), Math.max(...pcts), locale)}</strong>
                          </p>
                        )}
                        <p className="mt-1 font-semibold">{t.depends}</p>
                        <ul className="mt-2 space-y-2 border-l-2 border-line pl-3">
                          {p.lines.map((l) => (
                            <li key={l.code}>
                              <span className="block">{plainLabel(l.description, p.lines.map((x) => x.description))}</span>
                              <span className="block text-base">
                                {duty(l)} {t.today}. <strong className={`font-semibold ${colour(l)}`}>{what(l)}</strong>
                              </span>
                            </li>
                          ))}
                        </ul>
                      </>
                    )}
                    {p.from_all > 0 && (
                      <p className="mt-2 text-base text-muted">
                        {(p.from_india >= 1e6 ? t.buys : t.buysNone).replace("{all}", euros(p.from_all, locale, t)).replace("{india}", euros(p.from_india, locale, t))}
                      </p>
                    )}
                  </li>
                );
              })}
            </ul>
            <p className="mt-3 text-base text-muted">{t.sixDigit}</p>
          </>
        )}
      </div>
    </div>
  );
}
