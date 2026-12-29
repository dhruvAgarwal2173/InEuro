import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import GuideView from "@/components/GuideView";
import IecCheck from "@/components/IecCheck";
import OfficialGaps from "@/components/OfficialGaps";
import Prose from "@/components/Prose";
import { Rich } from "@/components/Rich";
import StatusBadge from "@/components/StatusBadge";
import { getSchemes, type Verification } from "@/lib/catalog";
import { formatDate, getDictionary, languages } from "@/lib/i18n";

type P = { params: Promise<{ lang: string; slug: string }> };

export const dynamicParams = false;

export function generateStaticParams() {
  return languages.flatMap((lang) => getSchemes(lang).map((s) => ({ lang, slug: s.slug })));
}

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, slug } = await params;
  const s = getSchemes(lang).find((x) => x.slug === slug);
  return s ? { title: s.name, description: s.summary || undefined } : {};
}

const verifyTone: Record<Verification, string> = {
  primary: "bg-ok-bg text-ok",
  secondary: "bg-warn-bg text-warn",
  unverified: "bg-off-bg text-off",
};

// One section of the full details. With a key-facts card above it, the section starts closed:
// the reader already has the gist and opens what they need.
function Block({ title, text, more, closed }: { title: string; text: string; more: string; closed: boolean }) {
  if (!text.trim()) return null;
  if (!closed)
    return (
      <section className="mt-8">
        <h2 className="text-xl font-bold">{title}</h2>
        <Prose text={text} more={more} className="mt-2" />
      </section>
    );
  return (
    <details className="group border-b border-line">
      <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 py-2 [&::-webkit-details-marker]:hidden">
        <h3 className="text-lg font-bold">{title}</h3>
        <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted transition-transform group-open:rotate-180" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
          <path d="M6 9l6 6 6-6" />
        </svg>
      </summary>
      <Prose text={text} className="pb-5" />
    </details>
  );
}

export default async function SchemePage({ params }: P) {
  const { lang, slug } = await params;
  const dict = getDictionary(lang);
  const t = dict.schemes;
  const s = getSchemes(lang).find((x) => x.slug === slug);
  if (!s) notFound();
  const date = formatDate(s.valid_to, dict.locale);
  const checked = formatDate(s.verified_at, dict.locale);
  // "Remission of Duties … (RoDTEP)": the name is the title, and what stands in brackets a quiet line under it
  const named = /^(.+?) \((.+)\)$/.exec(s.name);

  return (
    <article data-scheme={s.slug}>
      <nav>
        <Link href={`/${lang}/schemes/`} className="-ml-1 inline-flex min-h-12 items-center gap-1.5 font-semibold text-accent">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M19 12H5M11 6l-6 6 6 6" />
          </svg>
          {t.back}
        </Link>
      </nav>

      <h1 className="mt-3 text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">
        {named ? named[1] : s.name}
        {named && <span className="mt-2 block font-sans text-base font-normal leading-normal tracking-normal text-muted">{named[2]}</span>}
      </h1>
      {/* A closing date is the fact a reader can least afford to miss, so it gets the loudest line on the page. */}
      {date && s.status !== "active" ? (
        <p className={`mt-4 grid grid-cols-[2.75rem_1fr] items-center gap-x-3 rounded-2xl px-4 py-3.5 ${s.status === "expired" ? "bg-off-bg text-off" : "bg-warn-bg text-warn"}`} data-deadline>
          <span aria-hidden="true" className="row-span-2 flex size-11 items-center justify-center rounded-full ring-2 ring-inset ring-current">
            <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M12 7v5l3.5 2" />
            </svg>
          </span>
          <span className="block text-base font-semibold">{dict.status[s.status]}</span>
          <span className="block font-display text-[1.4375rem] font-extrabold leading-tight">
            {s.status === "expired" ? t.endedOn : t.endsOn} {date}
          </span>
        </p>
      ) : (
        <p className="mt-4 flex flex-wrap items-center gap-x-3 gap-y-2">
          <StatusBadge status={s.status} label={dict.status[s.status]} />
          {date && (
            <span className="text-base text-muted">
              {t.endsOn} {date}
            </span>
          )}
        </p>
      )}
      {/* The key-facts card says the same thing in fewer words, so the summary is shown only without one. */}
      {s.summary && !s.glance && <p className="mt-5 text-lg">{s.summary}</p>}

      {s.glance && (
        <section aria-labelledby="glance" className="card mt-6 p-5" data-glance>
          <h2 id="glance" className="text-xl font-bold">
            {t.glanceTitle}
          </h2>
          <dl className="mt-2 divide-y divide-line [&>div]:py-3">
            {(
              [
                [t.gets, s.glance.gets],
                [t.who, s.glance.who],
                [t.firstStep, s.glance.first_step],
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
          {s.glance.key_points.length > 0 && (
            <>
              <p className="mt-5 text-sm font-semibold text-muted">{t.remember}</p>
              <ul className="mt-1.5 space-y-2">
                {s.glance.key_points.map((kp) => (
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

      {s.lookup && (
        <p className="mt-4">
          <Link
            href={`/${lang}/schemes/${s.slug}/list/`}
            data-cta="open_lookup"
            className="flex min-h-14 w-full items-center justify-between gap-3 rounded-2xl border border-accent bg-surface px-5 py-3 text-lg font-semibold text-accent sm:inline-flex sm:w-auto"
          >
            {t.checkList}
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M5 12h14M13 6l6 6-6 6" />
            </svg>
          </Link>
        </p>
      )}

      {/* "Does this apply to me?" starts with the one condition a visitor can check in a minute */}
      {s.needs_iec && <IecCheck lang={lang} locale={dict.locale} t={dict.iec} place="scheme" />}

      {s.glance ? (
        <section className="mt-8" data-details>
          <h2 className="text-xl font-bold">{t.fullDetails}</h2>
          <div className="mt-2 border-t border-line">
            <Block title={t.benefit} text={s.benefit} more={t.readMore} closed />
            <Block title={t.eligibility} text={s.eligibility_text} more={t.readMore} closed />
            {/* the step-by-step guide below covers the same ground in order */}
            {!s.guide && <Block title={t.howToApply} text={s.how_to_apply} more={t.readMore} closed />}
          </div>
        </section>
      ) : (
        <>
          <Block title={t.benefit} text={s.benefit} more={t.readMore} closed={false} />
          <Block title={t.eligibility} text={s.eligibility_text} more={t.readMore} closed={false} />
          {!s.guide && <Block title={t.howToApply} text={s.how_to_apply} more={t.readMore} closed={false} />}
        </>
      )}


      {s.guide && <GuideView guide={s.guide} english={getSchemes("en").find((x) => x.slug === slug)?.guide ?? undefined} lang={lang} t={t} />}

      {s.portal_url && (
        <div className="mt-8">
          <a
            href={s.portal_url}
            target="_blank"
            rel="noopener noreferrer"
            data-cta="scheme_portal"
            className="btn min-h-14 w-full px-6 text-center text-lg sm:w-auto"
          >
            {t.portal}
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M14 5h5v5M19 5l-8 8M11 7H6v11h11v-5" />
            </svg>
          </a>
          <p className="mt-3 text-base text-muted">{t.portalHint}</p>
        </div>
      )}

      <OfficialGaps items={s.not_published} contact={s.contact} t={t} />

      {(s.sources.length > 0 || s.body) && (
        <details className="group mt-10 rounded-2xl border border-line">
          <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 px-5 [&::-webkit-details-marker]:hidden">
            <h2 className="text-lg font-bold">
              {t.sources} <span className="font-normal text-muted">({s.sources.length})</span>
            </h2>
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted transition-transform group-open:rotate-180" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M6 9l6 6 6-6" />
            </svg>
          </summary>
          <div className="px-5 pb-4">
            {s.body && (
              <p className="text-muted">
                {t.runBy} {s.body}
              </p>
            )}
            <ul className="mt-2">
              {s.sources.map((src) => (
                <li key={src.url}>
                  <a href={src.url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-12 items-center text-accent underline underline-offset-4">
                    {src.title}
                  </a>
                </li>
              ))}
            </ul>
          </div>
        </details>
      )}

      {/* a caution is shown only where the terms are not confirmed; when the catalogue was last updated is in the footer */}
      {s.verification !== "primary" && (
        <p className={`mt-8 flex gap-3 rounded-2xl p-4 font-medium ${verifyTone[s.verification]}`}>
          <svg aria-hidden="true" viewBox="0 0 24 24" className="mt-0.5 size-6 shrink-0" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <circle cx="12" cy="12" r="9" />
            <path d="M12 7.5v5.5M12 16.5v.01" />
          </svg>
          <span>
            {dict.verification[s.verification]}
            {checked && (
              <span className="block font-normal">
                {dict.verification.checkedOn} {checked}
              </span>
            )}
          </span>
        </p>
      )}
    </article>
  );
}
