import Link from "next/link";
import type { Dictionary } from "@/dictionaries/en";
import type { Guide, SiteLink } from "@/lib/catalog";
import Prose from "@/components/Prose";
import { Linked, Rich } from "@/components/Rich";
import { termsIn, type Term } from "@/lib/glossary";
import { getGlossaryText } from "@/lib/i18n";

const arrow = (
  <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
    <path d="M5 12h14M13 6l6 6-6 6" />
  </svg>
);

// A link to another page of this site, or (rarely) an outside address.
export function StepLink({ link, lang }: { link: SiteLink; lang: string }) {
  const cls = "mt-4 inline-flex min-h-12 items-center gap-2 rounded-xl border border-accent px-4 font-semibold text-accent";
  return /^https?:/.test(link.href) ? (
    <a href={link.href} target="_blank" rel="noopener noreferrer" className={cls}>
      {link.label}
      {arrow}
    </a>
  ) : (
    <Link href={`/${lang}/${link.href}/`} className={cls}>
      {link.label}
      {arrow}
    </Link>
  );
}

// Where on the official website a step happens. A menu path ("Dashboard – e-Scrip – Add New Account")
// is shown as the place first, then each thing to tap, in order. The arrow sits after each item,
// so a line that wraps ends with an arrow, and the lines after the first are indented.
function Where({ where, label }: { where: string; label: string }) {
  const parts = where.split(/\s+[–>]\s+|\s+-\s+/).map((x) => x.trim()).filter(Boolean);
  return (
    <div className="mt-3 rounded-xl bg-soft px-4 py-3" data-where>
      <p className="text-sm font-semibold text-muted">{label}</p>
      <ol className="mt-1 flex flex-wrap items-center gap-x-1 gap-y-2 pl-4">
        {parts.map((x, i) => (
          <li key={i} className={`flex min-w-0 max-w-full items-center gap-1 ${i === 0 ? "-ml-4" : ""}`}>
            <span className={`min-w-0 break-words font-semibold ${i === 0 ? "" : "rounded-lg border border-line bg-surface px-2.5 py-1"}`}>
              <Linked text={x} names />
            </span>
            {i < parts.length - 1 && (
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4 shrink-0 text-muted" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                <path d="M9 6l6 6-6 6" />
              </svg>
            )}
          </li>
        ))}
      </ol>
    </div>
  );
}

// What the official form asks for at a step. A long form is shown a few questions at a time.
function Fields({ fields, t }: { fields: Guide["steps"][number]["fields"]; t: Dictionary["schemes"] }) {
  const row = (f: { label: string; help: string }) => (
    <div key={f.label} className="py-2.5">
      <dt className="font-semibold">{f.label}</dt>
      {f.help && (
        <dd className="mt-0.5 text-base text-muted">
          <Rich text={f.help} />
        </dd>
      )}
    </div>
  );
  const first = fields.length > 7 ? fields.slice(0, 5) : fields;
  const rest = fields.slice(first.length);
  return (
    <div className="mt-5" data-fields>
      <p className="font-semibold">
        {t.asks} <span className="font-normal text-muted">({fields.length})</span>
      </p>
      <dl className="mt-1 divide-y divide-line">{first.map(row)}</dl>
      {rest.length > 0 && (
        <details className="group border-t border-line">
          <summary className="inline-flex min-h-11 cursor-pointer list-none items-center font-semibold text-accent underline underline-offset-4 [&::-webkit-details-marker]:hidden group-open:hidden">
            {t.allItems.replace("{n}", String(fields.length))}
          </summary>
          <dl className="divide-y divide-line">{rest.map(row)}</dl>
        </details>
      )}
    </div>
  );
}

// A short explanation that opens in place: what the thing is, how to get it, where to get help.
// Plain <details>, so it costs no script and works with a keyboard and a screen reader.
function Explain({ term: english, lang, t }: { term: Term; lang: string; t: Dictionary["schemes"] }) {
  const own = getGlossaryText(lang)?.[english.id];
  const term = own ? { ...english, name: own.name, what: own.what, get: own.get, links: english.links.map((l, i) => ({ ...l, label: own.links[i] || l.label })) } : english;
  return (
    <details className="group" data-explain={term.id}>
      {/* Quiet on purpose: the requirement above is what the reader must not miss; this is help for those who want it. */}
      <summary className="flex min-h-11 cursor-pointer list-none items-center gap-1.5 text-base text-muted [&::-webkit-details-marker]:hidden">
        <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4 shrink-0" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <circle cx="12" cy="12" r="9" />
          <path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.7.3-1 .9-1 1.7M12 17h.01" />
        </svg>
        <span className="underline decoration-dotted underline-offset-4">{t.whatIs.replace("{term}", term.name)}</span>
      </summary>
      <div className="mb-3 space-y-2 rounded-xl border border-line bg-surface px-3 py-3 text-base">
        <p>{term.what}</p>
        <p>
          <span className="font-semibold">{t.howToGet}</span> {term.get}
        </p>
        <ul className={term.links.length ? "space-y-1" : "hidden"}>
          {term.links.map((l) =>
            /^https?:/.test(l.href) ? (
              <li key={l.href}>
                <a href={l.href} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center text-accent underline underline-offset-4">
                  {l.label} {t.newTab}
                </a>
              </li>
            ) : (
              <li key={l.href}>
                <Link href={`/${lang}/${l.href}/`} className="inline-flex min-h-11 items-center text-accent underline underline-offset-4">
                  {l.label}
                </Link>
              </li>
            ),
          )}
        </ul>
      </div>
    </details>
  );
}

// The on-site walkthrough: what you need, what to keep ready, then each step with the
// questions the official form asks, so nothing on the government site is a surprise.
// english: the same guide in English, when `guide` is a translation. Help notes are found by the
// English names of things (IEC, ICEGATE), which a translation may spell in another script.
export default function GuideView({ guide, english, lang, t }: { guide: Guide; english?: Guide; lang: string; t: Dictionary["schemes"] }) {
  const explained = new Set<string>(); // each term is explained once per page, at its first mention
  return (
    <section className="mt-10">
      <h2 className="text-2xl font-bold">{t.guideTitle}</h2>

      {[
        { title: t.prerequisites, items: guide.prerequisites, en: english?.prerequisites },
        { title: t.documents, items: guide.documents, en: english?.documents },
      ].map(
        (b) =>
          b.items.length > 0 && (
            <div key={b.title} className="mt-6 rounded-2xl bg-soft p-5">
              <h3 className="text-lg font-bold">{b.title}</h3>
              <ul className="mt-2 space-y-2">
                {b.items.map((it, i) => (
                  <li key={it} className="flex gap-3">
                    <svg aria-hidden="true" viewBox="0 0 24 24" className="mt-1 size-5 shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M5 12.5l4.5 4.5L19 7.5" />
                    </svg>
                    <div className="min-w-0 flex-1">
                      <span className="font-semibold">{it}</span>
                      {termsIn(b.en?.length === b.items.length ? b.en[i] : it, explained).map((term) => (
                        <Explain key={term.id} term={term} lang={lang} t={t} />
                      ))}
                    </div>
                  </li>
                ))}
              </ul>
            </div>
          ),
      )}

      {/* The steps: the whole route first, then one step at a time. The first step is open. */}
      {guide.steps.length > 1 && <p className="mt-8 font-semibold">{t.stepsCount.replace("{total}", String(guide.steps.length))}</p>}
      <ol className="mt-3 space-y-3" data-steps>
        {guide.steps.map((st, i) => (
          <li key={st.title}>
            <details open={i === 0} className="group rounded-2xl border border-line bg-surface open:border-accent">
              <summary className="flex min-h-14 cursor-pointer list-none items-center gap-3 px-4 py-3 [&::-webkit-details-marker]:hidden">
                <span aria-hidden="true" className="flex size-9 shrink-0 items-center justify-center rounded-full bg-soft font-bold text-accent group-open:bg-accent group-open:text-accent-ink">
                  {i + 1}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block text-sm text-muted">{t.stepOf.replace("{n}", String(i + 1)).replace("{total}", String(guide.steps.length))}</span>
                  <span className="block text-lg font-bold leading-snug">{st.title}</span>
                </span>
                <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted transition-transform group-open:rotate-180" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M6 9l6 6 6-6" />
                </svg>
              </summary>
              <div className="px-4 pb-5">
                {st.where && <Where where={st.where} label={t.where} />}
                {st.text && <Prose text={st.text} className="mt-4" />}
                {termsIn([english?.steps[i]?.title, english?.steps[i]?.text].join(" ") || [st.title, st.text].join(" "), explained).map((term) => (
                  <Explain key={term.id} term={term} lang={lang} t={t} />
                ))}
                {st.fields.length > 0 && <Fields fields={st.fields} t={t} />}
                {st.link && <StepLink link={st.link} lang={lang} />}
              </div>
            </details>
          </li>
        ))}
      </ol>
    </section>
  );
}
