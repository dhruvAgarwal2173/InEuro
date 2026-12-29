import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import GuideView from "@/components/GuideView";
import OfficialGaps from "@/components/OfficialGaps";
import { getGuides } from "@/lib/catalog";
import { getDictionary, languages } from "@/lib/i18n";

type P = { params: Promise<{ lang: string; slug: string }> };

export const dynamicParams = false;

export function generateStaticParams() {
  return languages.flatMap((lang) => getGuides(lang).guides.map((g) => ({ lang, slug: g.slug })));
}

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, slug } = await params;
  const g = getGuides(lang).guides.find((x) => x.slug === slug);
  return g ? { title: g.title, description: g.summary || undefined } : {};
}

export default async function GuidePage({ params }: P) {
  const { lang, slug } = await params;
  const dict = getDictionary(lang);
  const g = getGuides(lang).guides.find((x) => x.slug === slug);
  if (!g) notFound();
  const tone = g.verification === "primary" ? "bg-ok-bg text-ok" : g.verification === "secondary" ? "bg-warn-bg text-warn" : "bg-off-bg text-off";
  return (
    <article>
      <h1 className="text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">{g.title}</h1>
      {g.summary && <p className="mt-4 text-lg">{g.summary}</p>}

      <GuideView guide={g.guide} english={getGuides("en").guides.find((x) => x.slug === slug)?.guide} lang={lang} t={dict.schemes} />

      <OfficialGaps items={g.not_published} contact={g.contact} t={dict.schemes} />

      {g.sources.length > 0 && (
        <section className="mt-10">
          <h2 className="text-xl font-bold">{dict.schemes.sources}</h2>
          <ul className="mt-2">
            {g.sources.map((src) => (
              <li key={src.url}>
                <a href={src.url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-12 items-center text-accent underline underline-offset-4">
                  {src.title}
                </a>
              </li>
            ))}
          </ul>
        </section>
      )}
      {g.verification !== "primary" && <p className={`mt-8 rounded-2xl p-4 font-medium ${tone}`}>{dict.verification[g.verification]}</p>}
    </article>
  );
}
