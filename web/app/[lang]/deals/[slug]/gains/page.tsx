import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import TariffSearch from "@/components/TariffSearch";
import { getDealTariff, getDeals } from "@/lib/catalog";
import { formatDate, getDictionary, languages } from "@/lib/i18n";
import { dutyRange, euros } from "@/lib/money";

type P = { params: Promise<{ lang: string; slug: string }> };

export const dynamicParams = false;

// Only deals whose tariff schedule has been loaded (make deal-tariff) have this page.
export function generateStaticParams() {
  return languages.flatMap((lang) =>
    getDeals(lang)
      .filter((d) => getDealTariff(d.slug))
      .map((d) => ({ lang, slug: d.slug })),
  );
}

export async function generateMetadata({ params }: P): Promise<Metadata> {
  return { title: getDictionary((await params).lang).gains.title };
}

const FIRST = 12; // groups shown before "Show all"

export default async function GainsPage({ params }: P) {
  const { lang, slug } = await params;
  const dict = getDictionary(lang);
  const t = dict.gains;
  const deal = getDeals(lang).find((x) => x.slug === slug);
  const tariff = getDealTariff(slug);
  if (!deal || !tariff) notFound();
  const num = (n: number) => new Intl.NumberFormat(dict.locale).format(n);
  const when = (g: { lines: number; day_one: number; free_year: number }) =>
    g.day_one === g.lines ? t.dayOne : g.day_one * 2 >= g.lines ? t.mostDayOne.replace("{n}", String(g.free_year)) : t.byYear.replace("{n}", String(g.free_year));
  const card = (g: (typeof tariff.top)[number]) => (
    <li key={g.heading} className="rounded-2xl border border-line bg-surface p-4" data-heading={g.heading}>
      <p className="font-semibold">{g.name.split(";")[0]}</p>
      <p className="mt-1 text-lg">
        <strong className="font-bold">{dutyRange(g.duty_min, g.duty_max, dict.locale)}</strong> {t.today}
        <span className="block font-bold text-ok">{when(g)}</span>
      </p>
      <p className="mt-1 text-base text-muted">
        {(g.from_india >= 1e6 ? t.buys : t.buysNone).replace("{all}", euros(g.from_all, dict.locale, t)).replace("{india}", euros(g.from_india, dict.locale, t))}
      </p>
      <p className="mt-1 text-sm text-muted">
        {t.code}: <span className="font-mono tracking-wide">{g.heading}</span>
      </p>
    </li>
  );

  return (
    <article data-gains={slug}>
      <nav>
        <Link href={`/${lang}/deals/${slug}/`} className="-ml-1 inline-flex min-h-12 items-center gap-1.5 font-semibold text-accent">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M19 12H5M11 6l-6 6 6 6" />
          </svg>
          {deal.title}
        </Link>
      </nav>
      <h1 className="mt-3 text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">{t.title}</h1>
      <p className="mt-3 text-lg text-muted">{t.intro}</p>
      {deal.status === "signed" && <p className="mt-4 rounded-2xl bg-warn-bg p-4 font-medium text-warn">{t.notYet}</p>}

      <section className="mt-8">
        <h2 className="text-xl font-bold">{t.findTitle}</h2>
        <TariffSearch deal={slug} src={tariff.src} id={`${slug}-tariff`} count={tariff.count} locale={dict.locale} t={t} />
      </section>

      {tariff.top.length > 0 && (
        <section className="mt-10" data-top>
          <h2 className="text-xl font-bold">{t.topTitle}</h2>
          <p className="mt-2 text-muted">{t.topIntro}</p>
          <ol className="mt-4 space-y-3">{tariff.top.slice(0, FIRST).map(card)}</ol>
          {tariff.top.length > FIRST && (
            <details className="group mt-3">
              <summary className="flex min-h-12 cursor-pointer list-none items-center gap-2 font-semibold text-accent underline underline-offset-4 group-open:hidden [&::-webkit-details-marker]:hidden">
                {t.showAll.replace("{n}", String(tariff.top.length))}
              </summary>
              <ol className="space-y-3">{tariff.top.slice(FIRST).map(card)}</ol>
            </details>
          )}
        </section>
      )}

      <section className="mt-10">
        <h2 className="text-xl font-bold">{t.countsTitle}</h2>
        <ul className="mt-3 space-y-2">
          {(["free_now", "staged", "quota", "partial", "excluded"] as const).map(
            (k) =>
              tariff.counts[k] > 0 && (
                <li key={k} className="flex gap-3">
                  <strong className="w-16 shrink-0 text-right text-lg font-bold tabular-nums">{num(tariff.counts[k])}</strong>
                  <span>{t.counts[k]}</span>
                </li>
              ),
          )}
        </ul>
      </section>

      <section className="mt-10 rounded-2xl bg-soft p-5">
        <h2 className="text-xl font-bold">{t.limitsTitle}</h2>
        <ul className="mt-3 list-disc space-y-2 pl-5">
          {t.limits.map((x) => (
            <li key={x}>{x}</li>
          ))}
        </ul>
      </section>

      <section className="mt-10">
        <h2 className="text-xl font-bold">{t.readyTitle}</h2>
        <ol className="mt-3 space-y-3">
          {t.ready.map((r, i) => (
            <li key={r.href} className="rounded-2xl border border-line bg-surface p-4">
              <p>
                <span className="font-semibold text-accent">{i + 1}. </span>
                {r.text}
              </p>
              <Link href={`/${lang}/${r.href}/`} data-cta="gains_ready" className="mt-1 inline-flex min-h-11 items-center font-semibold text-accent underline underline-offset-4">
                {r.label}
              </Link>
            </li>
          ))}
        </ol>
      </section>

      <details className="group mt-10 rounded-2xl border border-line">
        <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 px-5 [&::-webkit-details-marker]:hidden">
          <h2 className="text-lg font-bold">{t.sourcesTitle}</h2>
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted transition-transform group-open:rotate-180" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M6 9l6 6 6-6" />
          </svg>
        </summary>
        <div className="px-5 pb-4">
          <ul>
            {(
              [
                [tariff.name, tariff.url],
                [tariff.notes_name, tariff.notes_url],
                [tariff.trade?.name ?? "", tariff.trade?.page ?? ""],
              ] as const
            ).map(
              ([title, url]) =>
                title &&
                url && (
                  <li key={url}>
                    <a href={url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-12 items-center text-accent underline underline-offset-4">
                      {title}
                    </a>
                  </li>
                ),
            )}
          </ul>
          {tariff.trade && (
            <p className="mt-2 text-sm text-muted">
              {t.readOn.replace("{year}", String(tariff.trade.year)).replace("{date}", formatDate(tariff.trade.read_on, dict.locale))} {tariff.trade.credit}
            </p>
          )}
        </div>
      </details>
    </article>
  );
}
