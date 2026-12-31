import type { Metadata } from "next";
import PrivacyRecord from "@/components/PrivacyRecord";
import { getDictionary } from "@/lib/i18n";

export async function generateMetadata({ params }: { params: Promise<{ lang: string }> }): Promise<Metadata> {
  return { title: getDictionary((await params).lang).privacy.title };
}

// Where a visitor writes to have their record deleted. Given when the public site is built
// (deploy/build-site.sh refuses to build without it). A local run has none and says so.
const CONTACT = process.env.NEXT_PUBLIC_CONTACT_EMAIL || "";

// What the site keeps about a visitor, why, for how long, and what they can do about it.
// The words are in dictionaries/en.ts (`privacy`), taken from docs/PRIVACY-DRAFT.md, Part 1.
export default async function Privacy({ params }: { params: Promise<{ lang: string }> }) {
  const { lang } = await params;
  const t = getDictionary(lang).privacy;
  const [before, after] = t.erase.text.split("{email}");
  const choice = "mt-3";
  return (
    <article data-privacy>
      <h1 className="text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">{t.title}</h1>
      <p className="mt-4 text-lg">{t.intro}</p>

      <p className="mt-6">{t.keptLead}</p>
      <ul className="mt-3 divide-y divide-line rounded-2xl border border-line bg-surface px-4">
        {t.kept.map((k) => (
          <li key={k.what} className="py-3">
            <p className="font-semibold">{k.what}</p>
            {(k.example || k.from) && (
              <p className="mt-0.5 text-muted">
                {k.example && (
                  <>
                    {t.example} {k.example}.{" "}
                  </>
                )}
                {k.from}
              </p>
            )}
          </li>
        ))}
      </ul>
      <p className="mt-3">{t.keptNote}</p>

      <h2 className="mt-10 text-xl font-bold">{t.whyTitle}</h2>
      <ol className="mt-2 list-decimal space-y-2 pl-6">
        {t.why.map((w) => (
          <li key={w.title}>
            <strong className="font-semibold">{w.title}</strong> {w.text}
          </li>
        ))}
      </ol>
      <p className="mt-3">{t.whyNote}</p>

      <h2 className="mt-10 text-xl font-bold">{t.whoTitle}</h2>
      <ul className="mt-2 space-y-2">
        {t.who.map((w) => (
          <li key={w.who}>
            <strong className="font-semibold">{w.who}.</strong> {w.what} {w.why}
          </li>
        ))}
      </ul>
      <p className="mt-3">{t.where}</p>

      <h2 className="mt-10 text-xl font-bold">{t.longTitle}</h2>
      <p className="mt-2">{t.long}</p>

      <h2 className="mt-10 text-xl font-bold">{t.choicesTitle}</h2>
      <ul className="mt-1">
        <li className={choice}>
          <strong className="font-semibold">{t.dnt.title}</strong> {t.dnt.text}
        </li>
        <li className={choice}>
          <strong className="font-semibold">{t.see.title}</strong> <PrivacyRecord label={t.see.link} />
        </li>
        {/* Shown only when the build was given an address to write to (CONTACT_EMAIL). Without one the page
            does not promise deletion by email: the record still goes after the retention period. */}
        {CONTACT && (
          <li className={choice}>
            <strong className="font-semibold">{t.erase.title}</strong> {before}
            <a href={`mailto:${CONTACT}`} data-cta="privacy_email" className="break-all font-semibold text-accent underline underline-offset-4">
              {CONTACT}
            </a>
            {after}
          </li>
        )}
        <li className={choice}>
          <strong className="font-semibold">{t.clear.title}</strong> {t.clear.text}
        </li>
        <li className={choice}>
          <strong className="font-semibold">{t.complain.title}</strong> {CONTACT ? t.complain.text : t.complain.text.replace(/^[^.।]*[.।]\s+/, "")}
        </li>
      </ul>

      <h2 className="mt-10 text-xl font-bold">{t.childrenTitle}</h2>
      <p className="mt-2">{t.children}</p>
    </article>
  );
}
