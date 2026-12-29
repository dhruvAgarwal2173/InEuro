"use client";

import Link from "next/link";
import { usePathname, useServerInsertedHTML } from "next/navigation";
import { useEffect, useLayoutEffect, useRef } from "react";
import { KEYS } from "@/lib/paths";

const useBeforePaint = typeof window === "undefined" ? useEffect : useLayoutEffect;

// Runs before the first paint (inline, written into the page once): marks <html> when this device has
// already been shown the notice, and the stylesheet then gives the notice no room (globals.css).
const MARK_NOTICED = `try{if(localStorage.getItem(${JSON.stringify(KEYS.notice)}))document.documentElement.setAttribute("data-noticed","")}catch(e){}`;

// Whether the notice is put away for this visit: what the inline script found, or closed since. Memory only.
// (Where storage is closed to the page nothing is remembered, and the notice is shown on every visit.)
let away: boolean | undefined;
function remember() {
  try {
    localStorage.setItem(KEYS.notice, "1");
  } catch {}
}

// The one line shown on a first visit: what the site keeps, and where to read more (docs/DEPLOY.md,
// "The notice on first visit"). It is part of the static page, so nothing moves when the script starts;
// a device that has seen it never paints it. It asks nothing and blocks nothing: every page works with it
// open. Closing it, opening the privacy page or leaving the site means it has been shown.
export default function Notice({ lang, t }: { lang: string; t: { label: string; text: string; details: string; ok: string } }) {
  const path = usePathname();
  const written = useRef(false);
  useServerInsertedHTML(() => {
    if (written.current) return null;
    written.current = true;
    return <script dangerouslySetInnerHTML={{ __html: MARK_NOTICED }} />;
  });

  // the mark is kept right when the language changes (the page's <html> is drawn again)
  useBeforePaint(() => {
    away ??= document.documentElement.hasAttribute("data-noticed");
    document.documentElement.toggleAttribute("data-noticed", away);
  }, [lang]);

  // Shown once: after this visit it is not shown again, whether or not it was closed.
  useEffect(() => {
    addEventListener("pagehide", remember);
    return () => removeEventListener("pagehide", remember);
  }, []);

  const close = () => {
    remember();
    away = true;
    document.documentElement.setAttribute("data-noticed", "");
  };

  if (path === `/${lang}/privacy/`) return null; // the page it points to says all of it
  return (
    <aside aria-label={t.label} className="border-b border-line bg-soft" data-notice>
      <div className="mx-auto flex max-w-2xl flex-wrap items-center gap-x-4 px-5 py-1.5 text-sm text-muted">
        <p className="min-w-0 flex-1 basis-64 py-1">
          {t.text}{" "}
          <Link href={`/${lang}/privacy/`} onClick={close} data-cta="notice_details" className="font-semibold text-accent underline underline-offset-4">
            {t.details}
          </Link>
        </p>
        <button type="button" onClick={close} data-cta="notice_ok" className="-mr-2 min-h-11 min-w-11 shrink-0 rounded-lg px-2 font-semibold text-accent underline underline-offset-4">
          {t.ok}
        </button>
      </div>
    </aside>
  );
}
