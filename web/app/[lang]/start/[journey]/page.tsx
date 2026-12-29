import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import IecCheck from "@/components/IecCheck";
import JourneyLink from "@/components/JourneyLink";
import { getGuides } from "@/lib/catalog";
import { getDictionary, languages } from "@/lib/i18n";

type P = { params: Promise<{ lang: string; journey: string }> };

export const dynamicParams = false;

export function generateStaticParams() {
  return languages.flatMap((lang) => getGuides(lang).journeys.map((j) => ({ lang, journey: j.id })));
}

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, journey } = await params;
  const j = getGuides(lang).journeys.find((x) => x.id === journey);
  return j ? { title: j.title } : {};
}

export default async function JourneyPage({ params }: P) {
  const { lang, journey } = await params;
  const dict = getDictionary(lang);
  const t = dict.start;
  const j = getGuides(lang).journeys.find((x) => x.id === journey);
  if (!j) notFound();
  return (
    <article>
      <nav>
        <Link href={`/${lang}/start/`} className="-ml-1 inline-flex min-h-12 items-center gap-1.5 font-semibold text-accent">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M19 12H5M11 6l-6 6 6 6" />
          </svg>
          {t.back}
        </Link>
      </nav>
      <h1 className="mt-3 text-[1.75rem] font-bold leading-tight tracking-tight">{j.title}</h1>
      {j.intro && <p className="mt-3 text-lg text-muted">{j.intro}</p>}
      {/* choosing these steps tells us whether the visitor exports already; an exporter is asked to confirm the IEC */}
      <IecCheck lang={lang} locale={dict.locale} t={dict.iec} place="prompt" says={j.id === "grow" ? "yes" : "no"} />
      <ol className="mt-6 space-y-4">
        {j.steps.map((s, i) => (
          <li key={s.title} id={`step-${i + 1}`} className="scroll-mt-24 rounded-2xl border border-line bg-surface p-5 target:border-2 target:border-accent">
            <p className="text-base font-semibold text-accent">
              {t.stepWord} {i + 1}
            </p>
            <h2 className="mt-1 text-lg font-bold">{s.title}</h2>
            {s.text && <p className="mt-2">{s.text}</p>}
            {s.link && (
              <JourneyLink
                href={/^https?:/.test(s.link.href) ? s.link.href : `/${lang}/${s.link.href}/`}
                id={j.id}
                step={i}
                className="mt-4 inline-flex min-h-12 items-center gap-2 rounded-xl bg-accent px-4 font-semibold text-accent-ink"
              >
                {s.link.label}
                <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M5 12h14M13 6l6 6-6 6" />
                </svg>
              </JourneyLink>
            )}
          </li>
        ))}
      </ol>
    </article>
  );
}
