"use client";

import { usePathname, useRouter } from "next/navigation";
import { useRef } from "react";

// The language menu in the header. Each entry is a link to the same page in that language, followed
// inside the site with no page load, and with the query string kept: a shared plan keeps its product.
// The choice is remembered on this device so the site opens in it next time.
export default function LangSwitch({ lang, names, label }: { lang: string; names: Record<string, string>; label: string }) {
  const rest = (usePathname() || `/${lang}/`).replace(/^\/[^/]+/, "");
  const router = useRouter();
  const menu = useRef<HTMLDetailsElement>(null);
  return (
    <details ref={menu} className="relative" data-lang-switch>
      <summary aria-label={label} className="inline-flex min-h-12 cursor-pointer list-none items-center gap-1 rounded-lg px-2 font-semibold text-accent [&::-webkit-details-marker]:hidden">
        <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M4 5h9M8.5 3v2M6 5c.6 3.6 3 6.3 6 7.5M11.5 5c-.7 4-3.2 7-7 8.5M12.5 20l4-9 4 9M14 17h5" />
        </svg>
        <span lang={lang} className="hidden sm:inline">{names[lang] || lang}</span>
      </summary>
      <ul className="absolute right-0 z-20 mt-1 max-h-[70vh] w-48 overflow-y-auto rounded-xl border border-line bg-surface p-1 shadow-lg">
        {Object.entries(names).map(([code, name]) => (
          <li key={code}>
            <a
              href={`/${code}${rest}`}
              lang={code}
              hrefLang={code}
              aria-current={code === lang ? "true" : undefined}
              onClick={(e) => {
                try {
                  localStorage.setItem("lang", code);
                } catch {}
                // a plain link without the script, and for "open in a new tab"
                if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                e.preventDefault();
                if (menu.current) menu.current.open = false;
                if (code !== lang) router.push(`/${code}${rest}${location.search}`);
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
