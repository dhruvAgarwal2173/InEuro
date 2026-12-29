"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { getPlace, setPlace, type Place } from "@/lib/journey";

export interface BarJourney {
  id: string;
  steps: { title: string; href: string }[]; // href "" when the step has no page of its own
}

// Shown on every page reached from a journey: where the visitor is in their steps,
// a way back to the list, and the next step. Without it, a scheme or list page is a dead end.
export default function JourneyBar({ lang, journeys, t }: { lang: string; journeys: BarJourney[]; t: { yourSteps: string; stepWord: string; of: string; backToSteps: string; next: string } }) {
  const path = usePathname();
  const [place, set] = useState<Place | null>(null);

  useEffect(() => {
    // Choosing again on the start page ends the current journey.
    if (path === `/${lang}/start/`) setPlace(null);
    set(getPlace());
  }, [path, lang]);

  const j = place && journeys.find((x) => x.id === place.id);
  if (!place || !j || path.startsWith(`/${lang}/start/`) || path === `/${lang}/`) return null;
  const home = `/${lang}/start/${j.id}/`;
  const nextIndex = place.step + 1;
  const next = j.steps[nextIndex];
  const btn = "inline-flex min-h-12 items-center gap-1.5 rounded-xl px-3 font-semibold";

  return (
    <nav aria-label={t.yourSteps} className="sticky top-0 z-10 border-b border-line bg-soft">
      <div className="mx-auto flex max-w-2xl items-center justify-between gap-x-2 px-5">
        <Link href={`${home}#step-${place.step + 1}`} className={`${btn} -ml-3 shrink-0 text-accent`}>
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M19 12H5M11 6l-6 6 6 6" />
          </svg>
          {t.backToSteps}
          <span className="font-normal text-muted">
            {place.step + 1} {t.of} {j.steps.length}
          </span>
        </Link>
        {next && (
          <Link
            href={next.href ? `/${lang}/${next.href}/` : `${home}#step-${nextIndex + 1}`}
            onClick={() => setPlace({ id: j.id, step: nextIndex })}
            data-cta="journey_next"
            className={`${btn} -mr-3 min-w-0 text-accent`}
          >
            <span className="truncate">
              {t.next}: {next.title}
            </span>
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M5 12h14M13 6l6 6-6 6" />
            </svg>
          </Link>
        )}
      </div>
    </nav>
  );
}
