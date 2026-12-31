import type { Metadata } from "next";
import { getDealTariff } from "@/lib/catalog";
import Link from "next/link";
import Intake from "@/components/Intake";
import { getDictionary } from "@/lib/i18n";
import { base } from "@/lib/paths";
import { preview } from "@/lib/preview";

// The title and description come from the layout. This adds the page's own address to the link preview.
export async function generateMetadata({ params }: { params: Promise<{ lang: string }> }): Promise<Metadata> {
  const { lang } = await params;
  return preview(getDictionary(lang), `/${lang}/`);
}

export default async function Home({ params }: { params: Promise<{ lang: string }> }) {
  const { lang } = await params;
  const dict = getDictionary(lang);
  const t = dict.home;
  const G = dict.gains;
  const I = dict.intake;
  const S = t.search;
  return (
    <>
      <h1 className="text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">{I.heading}</h1>
      <p className="mt-3 text-lg text-muted">{I.sub}</p>

      <Intake
        lang={lang}
        t={I}
        voice={{ code: G.code, send: S.send, speak: S.speak, stop: S.stop, listening: S.listening, writing: S.writing, micBlocked: S.micBlocked, notHeard: S.notHeard }}
        stage={dict.plan.stage}
        src={base("/catalog/deals/eu-tariff.json")}
        // the questions are still in English for a language whose wording has not been translated: a voice must read them as English
        sayLang={I.stateQ === getDictionary("en").intake.stateQ ? "en" : lang}
      />

      <section aria-labelledby="how" className="mt-14">
        <h2 id="how" className="text-2xl font-bold">
          {t.howTitle}
        </h2>
        <ol className="mt-6 space-y-6">
          {t.steps.map((s, i) => (
            <li key={s.title} className="relative flex gap-4 not-last:before:absolute not-last:before:-bottom-5 not-last:before:left-[1.1875rem] not-last:before:top-11 not-last:before:border-l-2 not-last:before:border-dotted not-last:before:border-edge">
              <span aria-hidden="true" className="flex size-10 shrink-0 items-center justify-center rounded-full bg-tint font-display text-lg font-extrabold text-tint-ink">
                {i + 1}
              </span>
              <div>
                <h3 className="text-lg font-semibold">{s.title}</h3>
                <p className="mt-1 text-muted">{s.text}</p>
              </div>
            </li>
          ))}
        </ol>
      </section>

      <section aria-labelledby="deals" className="card mt-14 p-5">
        <h2 id="deals" className="text-xl font-bold">
          {t.dealsTitle}
        </h2>
        <ul className="mt-4 space-y-4">
          <li className="flex gap-3">
            <span aria-hidden="true" className="flex size-7 shrink-0 items-center justify-center rounded-full bg-ok-bg text-ok">
              <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
                <path d="M5 12.5l4.5 4.5L19 7.5" />
              </svg>
            </span>
            <span>{t.dealsInForce}</span>
          </li>
          <li className="flex gap-3">
            <span aria-hidden="true" className="flex size-7 shrink-0 items-center justify-center rounded-full bg-info-bg text-info">
              <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                <circle cx="12" cy="12" r="8.5" />
                <path d="M12 7.5V12l3 2" />
              </svg>
            </span>
            <span>{t.dealsSigned}</span>
          </li>
        </ul>
        <Link href={`/${lang}/deals/`} data-cta="home_deals" className="btn-quiet mt-4">
          {t.dealsCta}
        </Link>
      </section>
      {/* the product-by-product reading of the EU deal: the one question a maker asks first */}
      {getDealTariff("eu") && (
        <section className="mt-4 rounded-2xl bg-tint p-5" data-home-gains>
          <h2 className="text-xl font-bold">{G.homeTitle}</h2>
          <p className="mt-2">{G.homeText}</p>
          <Link href={`/${lang}/deals/eu/gains/`} data-cta="home_gains" className="btn-quiet mt-4">
            {G.homeCta}
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M5 12h14M13 6l6 6-6 6" />
            </svg>
          </Link>
        </section>
      )}
    </>
  );
}
