import type { Metadata } from "next";
import Link from "next/link";
import CategoryFilter from "@/components/CategoryFilter";
import StatusBadge from "@/components/StatusBadge";
import { CATEGORIES, getSchemes } from "@/lib/catalog";
import { formatDate, getDictionary } from "@/lib/i18n";

type P = { params: Promise<{ lang: string }> };

export async function generateMetadata({ params }: P): Promise<Metadata> {
  return { title: getDictionary((await params).lang).schemes.title };
}

export default async function Schemes({ params }: P) {
  const { lang } = await params;
  const dict = getDictionary(lang);
  const t = dict.schemes;
  const schemes = getSchemes(lang);
  const groups = CATEGORIES.map((id) => ({ id, label: dict.category[id], items: schemes.filter((s) => s.category === id) })).filter(
    (g) => g.items.length,
  );

  // The three schemes most useful to a business that has not exported yet, by the stored ranking.
  const first = schemes
    .filter((s) => s.start_rank > 0 && s.status !== "expired")
    .sort((a, b) => a.start_rank - b.start_rank || a.slug.localeCompare(b.slug))
    .slice(0, 3);

  return (
    <>
      <h1 className="text-[2rem] font-bold leading-[1.1] tracking-tight sm:text-[2.75rem]">{t.title}</h1>
      <p className="mt-3 text-muted">{t.intro}</p>

      {groups.length === 0 ? (
        <p className="mt-8 rounded-2xl bg-soft p-5">{t.empty}</p>
      ) : (
        <div className="mt-6">
          {first.length > 0 && (
            <section aria-labelledby="first" className="mb-8 rounded-2xl bg-soft p-5" data-first>
              <h2 id="first" className="text-xl font-bold">
                {t.startWith}
              </h2>
              <ol className="mt-3 space-y-3">
                {first.map((s, i) => (
                  <li key={s.slug} className="flex gap-3">
                    <span aria-hidden="true" className="flex size-8 shrink-0 items-center justify-center rounded-full bg-tint font-display font-extrabold text-tint-ink">
                      {i + 1}
                    </span>
                    <span className="min-w-0">
                      <Link href={`/${lang}/schemes/${s.slug}/`} prefetch={false} className="font-semibold text-accent underline underline-offset-4">
                        {s.name}
                      </Link>
                      <span className="mt-0.5 block text-base">{s.glance?.gets || s.summary}</span>
                    </span>
                  </li>
                ))}
              </ol>
            </section>
          )}
          <CategoryFilter
            label={t.filterLabel}
            allLabel={t.all}
            options={groups.map((g) => ({ id: g.id, label: g.label, count: g.items.length }))}
          >
            {groups.map((g) => (
              <section key={g.id} data-cat={g.id} aria-labelledby={`cat-${g.id}`}>
                <h2 id={`cat-${g.id}`} className="text-xl font-bold">
                  {g.label}
                </h2>
                <ul className="mt-4 space-y-4">
                  {g.items.map((s) => {
                    const date = formatDate(s.valid_to, dict.locale);
                    return (
                      <li key={s.slug} className="card relative p-5 focus-within:border-accent">
                        <h3 className="flex items-start justify-between gap-3 text-lg font-semibold leading-snug">
                          <Link
                            href={`/${lang}/schemes/${s.slug}/`}
                            prefetch={false}
                            className="min-w-0 after:absolute after:inset-0 after:rounded-2xl"
                          >
                            {s.name}
                          </Link>
                          <svg aria-hidden="true" viewBox="0 0 24 24" className="mt-0.5 size-5 shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                            <path d="M9 6l6 6-6 6" />
                          </svg>
                        </h3>
                        {(s.glance?.gets || s.summary) && <p className="mt-2">{s.glance?.gets || s.summary}</p>}
                        {/* a badge on every card says nothing: shown only when the scheme is not simply open */}
                        <p className={s.status === "active" && !date ? "hidden" : "mt-3 flex flex-wrap items-center gap-x-3 gap-y-2"}>
                          {s.status !== "active" && <StatusBadge status={s.status} label={dict.status[s.status]} />}
                          {date && (
                            <span className="text-base text-muted">
                              {s.status === "expired" ? t.endedOn : t.endsOn} {date}
                            </span>
                          )}
                        </p>
                      </li>
                    );
                  })}
                </ul>
              </section>
            ))}
          </CategoryFilter>
        </div>
      )}
    </>
  );
}
