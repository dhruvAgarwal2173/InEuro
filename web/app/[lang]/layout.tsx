import type { Metadata, Viewport } from "next";
import Link from "next/link";
import type { ReactNode } from "react";
import JourneyBar from "@/components/JourneyBar";
import LangSwitch from "@/components/LangSwitch";
import PlanBar from "@/components/PlanBar";
import Track from "@/components/Track";
import { catalogueUpdated, getGuides } from "@/lib/catalog";
import { getDictionary, languageNames, languages } from "@/lib/i18n";
import "../globals.css";

export const dynamicParams = false;

export function generateStaticParams() {
  return languages.map((lang) => ({ lang }));
}

export async function generateMetadata({ params }: { params: Promise<{ lang: string }> }): Promise<Metadata> {
  const t = getDictionary((await params).lang);
  return { title: { default: t.home.title, template: `%s | ${t.appName}` }, description: t.home.promise };
}

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#faf6ef" },
    { media: "(prefers-color-scheme: dark)", color: "#191411" },
  ],
};

export default async function LangLayout({ children, params }: { children: ReactNode; params: Promise<{ lang: string }> }) {
  const { lang } = await params;
  const t = getDictionary(lang);
  const updated = catalogueUpdated(lang);
  const journeys = getGuides(lang).journeys.map((j) => ({
    id: j.id,
    steps: j.steps.map((s) => ({ title: s.title, href: s.link && !/^https?:/.test(s.link.href) ? s.link.href : "" })),
  }));
  return (
    // an inline script (see PlanBar) may add `data-plan` to <html> before React starts
    <html lang={lang} suppressHydrationWarning>
      <body>
        <a
          href="#main"
          className="sr-only focus:not-sr-only focus:absolute focus:left-3 focus:top-3 focus:z-10 focus:rounded-lg focus:bg-surface focus:px-4 focus:py-3 focus:font-semibold"
        >
          {t.skipToContent}
        </a>
        <header className="border-b border-line">
          {/* On a narrow phone the links are set a little tighter so the way home keeps its place beside them.
              Where they still do not fit (320px, or a language with long words) they go to a second row: the home
              link is never squeezed to nothing and the page never scrolls sideways. */}
          <div className="mx-auto flex max-w-2xl items-center justify-between gap-x-2 px-5 max-[26rem]:flex-wrap max-[26rem]:gap-x-1">
            <Link href={`/${lang}/`} className="inline-flex min-h-14 min-w-0 items-center gap-2 text-base font-bold sm:text-lg">
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-7 shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <circle cx="12" cy="12" r="9" />
                <path d="M3 12h18M12 3c3 3.2 3 14.8 0 18M12 3c-3 3.2-3 14.8 0 18" />
              </svg>
              {/* three links and the language menu need the width on a phone: the name stays for screen readers */}
              <span className="max-[30rem]:sr-only">{t.appName}</span>
            </Link>
            <nav className="flex shrink-0 items-center text-base font-semibold max-[26rem]:text-[0.9375rem]">
              <Link href={`/${lang}/start/`} className="inline-flex min-h-12 items-center rounded-lg px-2 text-accent max-[26rem]:px-1">
                {t.start.navStart}
              </Link>
              <Link href={`/${lang}/schemes/`} className="inline-flex min-h-12 items-center rounded-lg px-2 text-accent max-[26rem]:px-1">
                {t.start.navSchemes}
              </Link>
              <Link href={`/${lang}/deals/`} className="inline-flex min-h-12 items-center rounded-lg px-2 text-accent max-[26rem]:px-1">
                {t.deals.nav}
              </Link>
              <LangSwitch lang={lang} names={languageNames} label={t.language} />
            </nav>
          </div>
        </header>
        <PlanBar lang={lang} t={{ bar: t.plan.bar, barProgress: t.plan.barProgress }} />
        <JourneyBar lang={lang} journeys={journeys} t={t.start} />
        {/* at least one screen tall, so the footer never comes into view while a page is still filling in */}
        <main id="main" className="mx-auto min-h-svh max-w-2xl px-5 pb-16 pt-8">
          {children}
        </main>
        <footer className="border-t border-line">
          <div className="mx-auto max-w-2xl px-5 py-8 text-base text-muted">
            <p>{t.footer}</p>
            {updated && (
              <p className="mt-2 text-sm" data-updated>
                {t.lastUpdated}: {updated}
              </p>
            )}
          </div>
        </footer>
        <Track lang={lang} />
      </body>
    </html>
  );
}
