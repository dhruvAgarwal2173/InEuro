import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import DealStatus from "@/components/DealStatus";
import { StepLink } from "@/components/GuideView";
import OfficialGaps from "@/components/OfficialGaps";
import { Rich } from "@/components/Rich";
import { getDealTariff, getDeals } from "@/lib/catalog";
import { getDictionary, languages } from "@/lib/i18n";

type P = { params: Promise<{ lang: string; slug: string }> };

export const dynamicParams = false;

export function generateStaticParams() {
  return languages.flatMap((lang) => getDeals(lang).map((d) => ({ lang, slug: d.slug })));
}

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, slug } = await params;
  const d = getDeals(lang).find((x) => x.slug === slug);
  return d ? { title: d.title, description: d.summary || undefined } : {};
}

export default async function DealPage({ params }: P) {
  const { lang, slug } = await params;
  const dict = getDictionary(lang);
  const t = dict.deals;
  const s = dict.schemes;
  const d = getDeals(lang).find((x) => x.slug === slug);
  if (!d) notFound();
  return (
    <article>
      <DealStatus deal={d} t={t} />
      <h1 className="mt-3 text-[1.75rem] font-bold leading-tight tracking-tight">{d.title}</h1>
      <p className="mt-1 text-muted">
        {d.short}
        {d.official_name && <span className="block text-sm">{d.official_name}</span>}
      </p>
      {!d.glance && d.summary && <p className="mt-5 text-lg">{d.summary}</p>}

      {d.glance && (
        <section aria-labelledby="glance" className="mt-6 rounded-2xl border-2 border-accent bg-surface p-5" data-glance>
          <h2 id="glance" className="text-base font-bold text-accent">
            {s.glanceTitle}
          </h2>
          <dl className="mt-3 space-y-4">
            {(
              [
                [s.gets, d.glance.gets],
                [s.who, d.glance.who],
                [s.firstStep, d.glance.first_step],
              ] as const
            ).map(
              ([label, text]) =>
                text && (
                  <div key={label}>
                    <dt className="text-sm font-semibold text-muted">{label}</dt>
                    <dd className="mt-0.5 text-lg font-medium leading-snug">
                      <Rich text={text} />
                    </dd>
                  </div>
                ),
            )}
          </dl>
          {d.glance.key_points.length > 0 && (
            <>
              <p className="mt-5 text-sm font-semibold text-muted">{s.remember}</p>
              <ul className="mt-1.5 space-y-2">
                {d.glance.key_points.map((kp) => (
                  <li key={kp} className="flex gap-2.5">
                    <svg aria-hidden="true" viewBox="0 0 24 24" className="mt-1 size-5 shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M5 12.5l4.5 4.5L19 7.5" />
                    </svg>
                    <span>
                      <Rich text={kp} />
                    </span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>
      )}

      {/* the deal's own product-by-product list, when it has been loaded */}
      {getDealTariff(d.slug) && (
        <p className="mt-4">
          <Link
            href={`/${lang}/deals/${d.slug}/gains/`}
            data-cta="deal_gains"
            className="flex min-h-14 w-full items-center justify-between gap-3 rounded-2xl border border-accent bg-surface px-5 py-3 text-lg font-semibold text-accent sm:inline-flex sm:w-auto"
          >
            {dict.gains.cta}
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M5 12h14M13 6l6 6-6 6" />
            </svg>
          </Link>
        </p>
      )}

      {d.steps.length > 0 && (
        <section className="mt-10" aria-labelledby="todo">
          <h2 id="todo" className="text-xl font-bold">
            {t.stepsTitle}
          </h2>
          <ol className="mt-5 space-y-6">
            {d.steps.map((st, i) => (
              <li key={st.title} className="flex gap-4" data-deal-step>
                <span aria-hidden="true" className="flex size-10 shrink-0 items-center justify-center rounded-full bg-soft text-lg font-bold text-accent">
                  {i + 1}
                </span>
                <div className="min-w-0">
                  <h3 className="text-lg font-semibold">{st.title}</h3>
                  {st.text && (
                    <p className="mt-1">
                      <Rich text={st.text} />
                    </p>
                  )}
                  {st.link && <StepLink link={st.link} lang={lang} />}
                </div>
              </li>
            ))}
          </ol>
        </section>
      )}

      {d.sections.length > 0 && (
        <section className="mt-10" aria-labelledby="details">
          <h2 id="details" className="text-xl font-bold">
            {t.detailsTitle}
          </h2>
          <div className="mt-3 space-y-3">
            {d.sections.map((sec, i) => (
              <details key={sec.title} open={i === 0} className="group rounded-2xl border border-line bg-surface" data-deal-section>
                <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 px-4 py-3 text-lg font-semibold [&::-webkit-details-marker]:hidden">
                  {sec.title}
                  <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted transition-transform group-open:rotate-180" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                    <path d="M6 9l6 6 6-6" />
                  </svg>
                </summary>
                <div className="px-4 pb-4">
                  {sec.intro && <p className="text-muted">{sec.intro}</p>}
                  <ul className="mt-3 space-y-3">
                    {sec.points.map((p) => (
                      <li key={p} className="flex gap-3">
                        <span aria-hidden="true" className="mt-2.5 size-1.5 shrink-0 rounded-full bg-accent" />
                        <span className="min-w-0">
                          <Rich text={p} />
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              </details>
            ))}
          </div>
        </section>
      )}

      <OfficialGaps items={d.not_published} contact={d.contact} t={s} />

      {d.sources.length > 0 && (
        <details className="mt-10 rounded-2xl border border-line">
          <summary className="flex min-h-14 cursor-pointer items-center px-4 text-lg font-semibold">
            {s.sources} ({d.sources.length})
          </summary>
          <ul className="px-4 pb-4">
            {d.sources.map((src) => (
              <li key={src.url}>
                <a href={src.url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-12 items-center text-accent underline underline-offset-4">
                  {src.title}
                </a>
              </li>
            ))}
          </ul>
        </details>
      )}
      {d.checked && <p className="mt-6 text-sm text-muted">{t.checked.replace("{date}", d.checked)}</p>}

      <Link href={`/${lang}/deals/`} className="mt-6 inline-flex min-h-12 items-center font-semibold text-accent underline underline-offset-4">
        {t.all}
      </Link>
    </article>
  );
}
