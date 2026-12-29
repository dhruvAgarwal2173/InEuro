"use client";

import Link from "next/link";
import { usePathname, useServerInsertedHTML } from "next/navigation";
import { useEffect, useLayoutEffect, useRef } from "react";
import { hasSubject, progress, savedRequest } from "@/lib/flow";
import { MARK_SAVED_PLAN } from "@/lib/mark";
import { visit, warm, whenIdle } from "@/lib/planCache";
import { readProfile, useProfile } from "@/lib/profile";

const useBeforePaint = typeof window === "undefined" ? useEffect : useLayoutEffect;

// A way back to the saved plan from every page except home and the plan itself.
// It is part of the static page, and hidden by the stylesheet until <html> carries the mark that the
// inline script in the layout sets before the first paint (lib/mark.ts).
export default function PlanBar({ lang, t }: { lang: string; t: { bar: string; barProgress: string } }) {
  const path = usePathname();
  const p = useProfile();
  const onPlan = path.startsWith(`/${lang}/plan`);

  // The inline script goes into the page as it is written out, once, and is never drawn by React in the
  // browser (a script React draws there does not run, and React says so).
  const written = useRef(false);
  useServerInsertedHTML(() => {
    if (written.current) return null;
    written.current = true;
    return <script dangerouslySetInnerHTML={{ __html: MARK_SAVED_PLAN }} />;
  });

  // The mark follows the profile from here on: a plan just saved, "Start again", or a change in another tab.
  // Read from the profile itself, not from this render: while the page is still hydrating the render sees an empty one.
  useBeforePaint(() => {
    document.documentElement.toggleAttribute("data-plan", hasSubject(readProfile()));
  }, [p, lang]);

  // Whatever is drawn after this was reached without a page load.
  useEffect(() => {
    visit.inside = true;
  }, []);

  // The saved plan is asked for when the browser is idle, so "My plan" opens at once. No paid call: it reads the database only.
  const body = onPlan ? null : savedRequest(p, lang);
  const key = body ? JSON.stringify(body) : "";
  useEffect(() => {
    if (!body) return;
    return whenIdle(() => warm(body));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  if (path === `/${lang}/` || onPlan) return null;
  const count = progress(p);
  return (
    <nav aria-label={t.bar} className="border-b border-line bg-soft" data-plan-bar>
      <div className="mx-auto flex max-w-2xl items-center px-5">
        <Link href={`/${lang}/plan/`} data-cta="plan_bar" className="-ml-3 inline-flex min-h-12 min-w-0 items-center gap-2 rounded-xl px-3 font-semibold text-accent">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2" />
          </svg>
          {t.bar}
          {count && <span className="truncate font-normal text-muted">{t.barProgress.replace("{done}", String(count.done)).replace("{total}", String(count.total))}</span>}
        </Link>
        {/* the same count, drawn: one pip for each step. Only where there is room: on a phone the words have the row */}
        {count && (
          <span aria-hidden="true" className="ml-auto hidden shrink-0 gap-1 pl-2 min-[30rem]:flex">
            {Array.from({ length: count.total }, (_, i) => (
              <i key={i} className={`h-1.5 w-[1.125rem] rounded-full ${i < count.done ? "bg-ok-solid" : "bg-edge/45"}`} />
            ))}
          </span>
        )}
      </div>
    </nav>
  );
}
