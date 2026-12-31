import type { Metadata, Viewport } from "next";
import localFont from "next/font/local";
import Link from "next/link";
import type { ReactNode } from "react";
import JourneyBar from "@/components/JourneyBar";
import LangSwitch from "@/components/LangSwitch";
import Notice from "@/components/Notice";
import PlanBar from "@/components/PlanBar";
import Track from "@/components/Track";
import { Mark, Wordmark } from "@/components/Wordmark";
import { catalogueUpdated, getGuides } from "@/lib/catalog";
import { getDictionary, languageNames, languages } from "@/lib/i18n";
import { preview } from "@/lib/preview";
import "../globals.css";

// The one web font: a single Latin-only weight for English headings and the plan's two numbers (15.7 KB, served
// with the site). Reading text and every Indian script stay in the phone's own fonts (globals.css: --font-display).
// "optional": the font is used only if it is there when the page is first drawn (it is preloaded, and kept by the
// browser after the first visit). It never swaps in later, so a heading never re-wraps under the reader's eyes.
const anek = localFont({
  src: "../fonts/AnekLatin-ExtraBold-latin.woff2",
  weight: "800",
  display: "optional",
  variable: "--font-anek",
  declarations: [{ prop: "unicode-range", value: "U+0020-007E, U+00A0-00FF, U+2013-2014, U+2018-2019, U+201C-201D, U+2026, U+20AC, U+20B9, U+2212" }],
});

export const dynamicParams = false;

export function generateStaticParams() {
  return languages.map((lang) => ({ lang }));
}

export async function generateMetadata({ params }: { params: Promise<{ lang: string }> }): Promise<Metadata> {
  const t = getDictionary((await params).lang);
  return {
    title: { default: `${t.home.title} | ${t.appName}`, template: `%s | ${t.appName}` },
    description: t.home.promise,
    applicationName: t.appName,
    ...preview(t),
  };
}

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#f3f4fa" },
    { media: "(prefers-color-scheme: dark)", color: "#0b0e1e" },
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
    <html lang={lang} className={anek.variable} suppressHydrationWarning>
      <body>
        <a
          href="#main"
          className="sr-only focus:not-sr-only focus:absolute focus:left-3 focus:top-3 focus:z-10 focus:rounded-lg focus:bg-surface focus:px-4 focus:py-3 focus:font-semibold"
        >
          {t.skipToContent}
        </a>
        <header className="border-b border-line">
          {/* On a phone the header has two rows: the name and the language on the first, the three links on the
              second. From 40rem, where the longest language still fits, it is one row. The name is drawn at
              every width and no link is ever dropped. */}
          <div className="mx-auto grid max-w-2xl grid-cols-[1fr_auto] items-center px-5 sm:grid-cols-[auto_1fr_auto] sm:gap-x-2">
            <Link href={`/${lang}/`} className="inline-flex min-h-14 items-center gap-2 justify-self-start rounded-lg sm:min-h-16">
              <Mark />
              <Wordmark label={t.appName} />
            </Link>
            <nav className="col-span-2 row-start-2 -mx-2.5 -mt-1 flex gap-2 pb-1 text-[0.9375rem] font-semibold sm:col-span-1 sm:col-start-2 sm:row-start-1 sm:m-0 sm:justify-end sm:gap-1 sm:p-0">
              <Link href={`/${lang}/start/`} className="inline-flex min-h-11 min-w-11 items-center justify-center whitespace-nowrap rounded-lg px-2.5 text-ink">
                {t.start.navStart}
              </Link>
              <Link href={`/${lang}/schemes/`} className="inline-flex min-h-11 min-w-11 items-center justify-center whitespace-nowrap rounded-lg px-2.5 text-ink">
                {t.start.navSchemes}
              </Link>
              <Link href={`/${lang}/deals/`} className="inline-flex min-h-11 min-w-11 items-center justify-center whitespace-nowrap rounded-lg px-2.5 text-ink">
                {t.deals.nav}
              </Link>
            </nav>
            <LangSwitch lang={lang} names={languageNames} label={t.language} />
          </div>
        </header>
        <Notice lang={lang} t={t.notice} />
        <PlanBar lang={lang} t={{ bar: t.plan.bar, barProgress: t.plan.barProgress }} />
        <JourneyBar lang={lang} journeys={journeys} t={t.start} />
        {/* at least one screen tall, so the footer never comes into view while a page is still filling in */}
        <main id="main" className="mx-auto min-h-svh max-w-2xl px-5 pb-16 pt-8">
          {children}
        </main>
        <footer className="border-t border-line bg-soft/50">
          <div className="mx-auto max-w-2xl px-5 py-8 text-base text-muted">
            {/* the route again, drawn out: from the mark to the ring */}
            <div className="mb-3.5 flex items-center gap-2.5 text-ink">
              <Mark className="size-[1.625rem]" />
              <Wordmark label={t.appName} className="h-3.5" />
              <span aria-hidden="true" className="flex-1 border-t-2 border-dotted border-edge opacity-70" />
              <span aria-hidden="true" className="size-3 shrink-0 rounded-full ring-[2.5px] ring-inset ring-accent" />
            </div>
            <p>{t.footer}</p>
            <p className="mt-2">
              <Link href={`/${lang}/privacy/`} data-cta="footer_privacy" className="inline-flex min-h-11 items-center font-semibold text-accent underline underline-offset-4">
                {t.privacy.link}
              </Link>
            </p>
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
