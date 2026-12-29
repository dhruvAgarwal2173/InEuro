"use client";

import { usePathname, useRouter } from "next/navigation";
import { useRef } from "react";
import { KEYS, base, inLanguage } from "@/lib/paths";

// The language menu in the header. Each entry is a link to the same page in that language, followed
// inside the site with no page load, and with the query string kept: a shared plan keeps its product.
// The choice is remembered on this device so the site opens in it next time.
export default function LangSwitch({ lang, names, label }: { lang: string; names: Record<string, string>; label: string }) {
  const path = usePathname();
  const router = useRouter();
  const menu = useRef<HTMLDetailsElement>(null);
  return (
    <details ref={menu} className="relative col-start-2 row-start-1 justify-self-end sm:col-start-3" data-lang-switch>
      <summary aria-label={label} className="inline-flex min-h-11 cursor-pointer list-none items-center gap-1.5 rounded-full border-[1.5px] border-edge bg-surface pl-2.5 pr-3 text-[0.9375rem] font-semibold text-ink [&::-webkit-details-marker]:hidden">
        <svg aria-hidden="true" viewBox="0 0 24 24" className="size-[1.125rem] shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M2.5 4h10M10.5 4v10M3.5 6.6c1.3-1.1 3.6-.9 3.6.8 0 1.1-1 1.6-2.1 1.6 1.3 0 2.4.6 2.4 1.9 0 1.8-2.6 2.2-4.1.8M7.1 9h3.4M12.5 20l4-9 4 9M14 17h5" />
        </svg>
        <span lang={lang}>{names[lang] || lang}</span>
        <svg aria-hidden="true" viewBox="0 0 24 24" className="size-4 shrink-0 text-muted" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
          <path d="M6 9l6 6 6-6" />
        </svg>
      </summary>
      <ul className="absolute right-0 z-20 mt-1 max-h-[70vh] w-48 overflow-y-auto rounded-2xl border border-line bg-surface p-1 shadow-card">
        {Object.entries(names).map(([code, name]) => (
          <li key={code}>
            <a
              // a plain link, so the base path is added by hand (lib/paths.ts); router.push below adds its own
              href={base(inLanguage(path, lang, code))}
              lang={code}
              hrefLang={code}
              aria-current={code === lang ? "true" : undefined}
              onClick={(e) => {
                try {
                  localStorage.setItem(KEYS.lang, code);
                } catch {}
                // a plain link without the script, and for "open in a new tab"
                if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                e.preventDefault();
                if (menu.current) menu.current.open = false;
                if (code !== lang) router.push(inLanguage(path, lang, code) + location.search);
              }}
              className={`flex min-h-11 items-center rounded-lg px-3 ${code === lang ? "bg-soft font-bold" : ""}`}
            >
              {name}
            </a>
          </li>
        ))}
      </ul>
    </details>
  );
}
