import type { Metadata } from "next";
import Link from "next/link";
import { getGuides } from "@/lib/catalog";
import { getDictionary, languages } from "@/lib/i18n";

type P = { params: Promise<{ lang: string }> };

export function generateStaticParams() {
  return languages.map((lang) => ({ lang }));
}

export async function generateMetadata({ params }: P): Promise<Metadata> {
  return { title: getDictionary((await params).lang).start.title };
}

export default async function StartPage({ params }: P) {
  const { lang } = await params;
  const t = getDictionary(lang).start;
  const { journeys } = getGuides(lang);
  return (
    <>
      <h1 className="text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">{t.title}</h1>
      <p className="mt-3 text-lg text-muted">{t.intro}</p>
      <ul className="mt-6 space-y-4">
        {journeys.map((j) => (
          <li key={j.id}>
            <Link
              href={`/${lang}/start/${j.id}/`}
              data-cta={`start_${j.id}`}
              className="flex min-h-24 items-center justify-between gap-4 rounded-2xl border-2 border-line bg-surface p-5 hover:border-accent"
            >
              <span>
                {j.short && <span className="block text-base font-semibold text-accent">{j.short}</span>}
                <span className="mt-1 block text-xl font-bold leading-snug">{j.title}</span>
              </span>
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-6 shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                <path d="M5 12h14M13 6l6 6-6 6" />
              </svg>
            </Link>
          </li>
        ))}
      </ul>
    </>
  );
}
