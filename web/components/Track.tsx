"use client";

import { usePathname } from "next/navigation";
import { useEffect } from "react";
import { setLang, track } from "@/lib/track";

let first = true;

export default function Track({ lang }: { lang: string }) {
  const path = usePathname();

  useEffect(() => {
    setLang(lang);
    const props: Record<string, number> = {};
    const ev = track("page_view", props);
    if (first && ev) {
      // Timings only make sense for the first (full) page load.
      const nav = performance.getEntriesByType("navigation")[0] as PerformanceNavigationTiming | undefined;
      if (nav) props.ttfb_ms = Math.round(nav.responseStart);
      try {
        new PerformanceObserver((list) => {
          const last = list.getEntries().pop();
          if (last) props.lcp_ms = Math.round(last.startTime);
        }).observe({ type: "largest-contentful-paint", buffered: true });
      } catch {}
    }
    first = false;
    const slug = document.querySelector("[data-scheme]")?.getAttribute("data-scheme");
    if (slug) track("scheme_opened", { slug });
  }, [path, lang]);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      const id = (e.target as Element | null)?.closest?.("[data-cta]")?.getAttribute("data-cta");
      if (id) track("cta_clicked", { id });
    };
    document.addEventListener("click", onClick);
    return () => document.removeEventListener("click", onClick);
  }, []);

  return null;
}
