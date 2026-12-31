"use client";

import { useEffect, useRef, useSyncExternalStore, type MouseEvent, type ReactNode } from "react";

export interface LeaveText {
  leaveTitle: string;
  leaveText: string;
  leaveGo: string;
  leaveStay: string;
}

// A link to an official site says nothing beside itself about opening a new tab. A tap on it asks
// first, in one dialog for the whole page (LeaveDialog), and the dialog's own button is the real link.
let asked = ""; // the address being asked about; "" when the dialog is closed
let mounted = 0; // pages without a LeaveDialog: the link just opens
const listeners = new Set<() => void>();
const set = (url: string) => {
  asked = url;
  listeners.forEach((f) => f());
};
const subscribe = (f: () => void) => {
  listeners.add(f);
  return () => void listeners.delete(f);
};

/** A link to another site, opened in a new tab after the page's dialog has said so. */
export function OutLink({ href, cta, className, children }: { href: string; cta?: string; className?: string; children: ReactNode }) {
  const ask = (e: MouseEvent) => {
    // a click that already asks for a new tab or window is left alone
    if (!mounted || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
    e.preventDefault();
    set(href);
  };
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" onClick={ask} aria-haspopup={mounted ? "dialog" : undefined} className={className} data-cta={cta} data-out>
      {children}
    </a>
  );
}

/** Once on a page that has OutLinks. */
export function LeaveDialog({ t }: { t: LeaveText }) {
  const url = useSyncExternalStore(subscribe, () => asked, () => "");
  const dialog = useRef<HTMLDialogElement>(null);
  const pressed = useRef<EventTarget | null>(null);
  useEffect(() => {
    mounted++;
    return () => {
      mounted--;
      set("");
    };
  }, []);
  useEffect(() => {
    const d = dialog.current;
    if (url && d && !d.open) d.showModal();
    if (!url && d?.open) d.close();
  }, [url]);
  let site = "";
  try {
    site = new URL(url).hostname.replace(/^www\./, "");
  } catch {}
  return (
    <dialog
      ref={dialog}
      aria-labelledby="leave-title"
      onClose={() => set("")}
      onMouseDown={(e) => (pressed.current = e.target)}
      onClick={(e) => e.target === dialog.current && pressed.current === dialog.current && set("")}
      className="form-dialog"
      data-leave
    >
      <div className="p-5">
        <h2 id="leave-title" className="text-lg font-bold">
          {t.leaveTitle}
        </h2>
        <p className="mt-2">{t.leaveText}</p>
        <p className="mt-2 break-all font-mono text-sm text-muted" data-leave-site>
          {site}
        </p>
        <div className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-2">
          {/* closed a moment later: the browser must still find the address when it follows the tap */}
          <a href={url || undefined} target="_blank" rel="noopener noreferrer" onClick={() => setTimeout(() => set(""), 0)} className="btn" data-leave-go>
            {t.leaveGo}
          </a>
          <button type="button" onClick={() => set("")} className="min-h-11 font-semibold text-accent underline underline-offset-4" data-leave-stay>
            {t.leaveStay}
          </button>
        </div>
      </div>
    </dialog>
  );
}
