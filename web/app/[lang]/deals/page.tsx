import type { Metadata } from "next";
import Link from "next/link";
import DealStatus from "@/components/DealStatus";
import { getDealTariff, getDeals } from "@/lib/catalog";
import { getDictionary } from "@/lib/i18n";

type P = { params: Promise<{ lang: string }> };

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang } = await params;
  const dict = getDictionary(lang);
  const t = dict.deals;
  return { title: t.title, description: t.intro };
}

export default async function DealsPage({ params }: P) {
  const { lang } = await params;
  const dict = getDictionary(lang);
  const t = dict.deals;
  const all = getDeals(lang);
  const deals = all.filter((d) => d.status !== "guide");
  const guide = all.find((d) => d.status === "guide");
  return (
    <>
      <h1 className="text-[1.75rem] font-bold leading-tight tracking-tight">{t.title}</h1>
      <p className="mt-4 text-lg text-muted">{t.intro}</p>

      <ul className="mt-8 space-y-4">
        {deals.map((d) => (
          <li key={d.slug}>
            <Link href={`/${lang}/deals/${d.slug}/`} data-cta={`deal_${d.slug}`} className="block rounded-2xl border border-line bg-surface p-5">
              <DealStatus deal={d} t={t} />
              <h2 className="mt-3 text-xl font-bold">{d.title}</h2>
              <p className="mt-0.5 text-muted">{d.short}</p>
              <p className="mt-3">{d.glance?.gets || d.summary}</p>
              <span className="mt-4 inline-flex min-h-11 items-center gap-2 font-semibold text-accent">
                {t.open}
                <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M5 12h14M13 6l6 6-6 6" />
                </svg>
              </span>
            </Link>
          </li>
        ))}
      </ul>

      {deals.filter((d) => getDealTariff(d.slug)).map((d) => (
        <section key={d.slug} className="mt-6 rounded-2xl border-2 border-accent bg-surface p-5">
          <h2 className="text-xl font-bold">{dict.gains.homeTitle}</h2>
          <p className="mt-2">{dict.gains.homeText}</p>
          <Link href={`/${lang}/deals/${d.slug}/gains/`} data-cta="deals_gains" className="mt-4 inline-flex min-h-12 items-center justify-center rounded-2xl bg-accent px-5 py-2.5 font-semibold text-accent-ink">
            {dict.gains.homeCta}
          </Link>
        </section>
      ))}

      {guide && (
        <section className="mt-10 rounded-2xl bg-soft p-5">
          <h2 className="text-xl font-bold">{t.claimTitle}</h2>
          <p className="mt-2">{t.claimText}</p>
          <Link href={`/${lang}/deals/${guide.slug}/`} data-cta="deal_claim" className="mt-4 inline-flex min-h-12 items-center justify-center rounded-2xl bg-accent px-5 py-2.5 font-semibold text-accent-ink">
            {t.claimCta}
          </Link>
        </section>
      )}
    </>
  );
}
