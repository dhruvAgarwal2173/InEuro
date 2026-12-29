import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import ProductSearch from "@/components/ProductSearch";
import { getLookupMeta, getSchemes } from "@/lib/catalog";
import { formatDate, getDictionary, languages } from "@/lib/i18n";
import { base } from "@/lib/paths";

type P = { params: Promise<{ lang: string; slug: string }> };

export const dynamicParams = false;

export function generateStaticParams() {
  return languages.flatMap((lang) =>
    getSchemes(lang)
      .filter((s) => s.lookup && getLookupMeta(s.lookup))
      .map((s) => ({ lang, slug: s.slug })),
  );
}

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, slug } = await params;
  const s = getSchemes(lang).find((x) => x.slug === slug);
  const meta = s?.lookup ? getLookupMeta(s.lookup) : null;
  return meta ? { title: meta.title } : {};
}

export default async function LookupPage({ params }: P) {
  const { lang, slug } = await params;
  const dict = getDictionary(lang);
  const t = dict.lookup;
  const s = getSchemes(lang).find((x) => x.slug === slug);
  const meta = s?.lookup ? getLookupMeta(s.lookup) : null;
  if (!s || !meta) notFound();
  const asOf = formatDate(meta.effective_from, dict.locale);

  return (
    <article>
      <nav>
        <Link href={`/${lang}/schemes/${s.slug}/`} className="-ml-1 inline-flex min-h-12 items-center gap-1.5 font-semibold text-accent">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M19 12H5M11 6l-6 6 6 6" />
          </svg>
          {t.back}
        </Link>
      </nav>
      <h1 className="mt-3 text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">{meta.title}</h1>
      <p className="mt-3 text-lg">{t.intro}</p>

      <ProductSearch src={base(`/catalog/lookups/${meta.id}.json`)} id={meta.id} count={meta.count} locale={dict.locale}
        t={t}
        garmentsHref={meta.id === "rodtep-4r" && getSchemes(lang).some((x) => x.slug === "rosctl") ? `/${lang}/schemes/rosctl/` : undefined}
      />

      <section className="mt-10 rounded-2xl bg-soft p-5">
        {asOf && (
          <p>
            {t.asOf} {asOf}.
          </p>
        )}
        {meta.source_url && (
          <p className="mt-1">
            {t.source}:{" "}
            <a href={meta.source_url} target="_blank" rel="noopener noreferrer" className="text-accent underline underline-offset-4">
              {meta.source_title || meta.source_url}
            </a>
          </p>
        )}
        {meta.not_applied.length > 0 && (
          <>
            <h2 className="mt-5 text-lg font-bold">{t.notAppliedTitle}</h2>
            <p className="mt-1">{t.notAppliedText}</p>
            <ul className="mt-1">
              {meta.not_applied.map((n) => (
                <li key={n.url}>
                  <a href={n.url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-12 items-center text-accent underline underline-offset-4">
                    {n.title}
                  </a>
                </li>
              ))}
            </ul>
          </>
        )}
      </section>
    </article>
  );
}
