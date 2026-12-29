"use client";

import { useState, type ReactNode } from "react";

interface Option {
  id: string;
  label: string;
  count: number;
}

// The scheme cards are server-rendered children; this only hides the
// category sections that are not selected.
export default function CategoryFilter({
  options,
  allLabel,
  label,
  children,
}: {
  options: Option[];
  allLabel: string;
  label: string;
  children: ReactNode;
}) {
  const [sel, setSel] = useState("");
  const chip =
    "min-h-12 shrink-0 rounded-full border-[1.5px] px-4 text-base font-medium aria-pressed:border-accent aria-pressed:bg-accent aria-pressed:text-accent-ink border-edge bg-surface text-ink";
  return (
    <>
      <div role="group" aria-label={label} className="-mx-5 flex gap-2 overflow-x-auto px-5 py-1">
        <button type="button" className={chip} aria-pressed={sel === ""} onClick={() => setSel("")}>
          {allLabel}
        </button>
        {options.map((o) => (
          <button key={o.id} type="button" className={chip} aria-pressed={sel === o.id} onClick={() => setSel(o.id)}>
            {o.label} <span className="opacity-80">({o.count})</span>
          </button>
        ))}
      </div>
      {sel && <style>{`#scheme-list>section:not([data-cat="${sel}"]){display:none}`}</style>}
      <div id="scheme-list" className="mt-6 space-y-10">
        {children}
      </div>
    </>
  );
}
