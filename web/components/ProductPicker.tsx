"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { apiBase } from "@/lib/api";
import { PROMPTS } from "@/lib/prompts";
import { safeName } from "@/lib/flow";
import type { SavedProduct } from "@/lib/profile";
import { track } from "@/lib/track";

const MAX_CHARS = 1200;
const SHOWN = 6;

export interface PickerText {
  label: string;
  hint: string;
  placeholder: string;
  pickTitle: string;
  loose: string;
  noMatch: string;
  listDown: string;
  thinking: string;
  code: string;
  // the microphone wording the old search already has (home.search)
  send: string;
  speak: string;
  stop: string;
  listening: string;
  writing: string;
  cancel: string;
}

// What the lookup sends back (server/internal/catalog/deallookup.go).
interface Product {
  hs6: string;
  name: string;
  heading: string;
  lines: { code: string; description: string }[];
}
interface Answer {
  by: "code" | "name" | "words" | "any_word" | "meaning" | "none";
  products: Product[];
}
// The published list, used only when the server cannot be reached: [code, description, ...]
type Row = [string, string, ...unknown[]];

// "Other" and "n.e.c." mean nothing alone: the name is cleaned the way the duty search cleans it.
const clean = (name: string) => name.replace(/\s*n\.e\.c\.( in (heading|item|chapter)[^;,)]*)?/gi, "").replace(/\s+([;,)])/g, "$1").replace(/[;,\s]+$/, "").trim();
const nameOf = (p: Product) => {
  const own = clean(p.name || "");
  if (own) return own;
  const kind = p.lines.length === 1 && !/^others?\.?$/i.test(p.lines[0].description.trim()) ? p.lines[0].description : "";
  return [clean((p.heading || "").split(";")[0]), kind].filter(Boolean).join(": ");
};
const spaced = (c: string) => `${c.slice(0, 4)} ${c.slice(4)}`;

// The one box on the home page. Typing shows product matches to tap (no paid call: `words=1`).
// A whole sentence goes out through `onSend` instead. The mic button beside the box only says
// "the person wants to speak" (`onMic`): the recording and its states belong to the flow (lib/flow.ts).
// What is typed and the matches under it live here: they are a widget, not part of the flow.
export default function ProductPicker({
  t,
  src,
  busy,
  opening,
  off,
  mic,
  seconds,
  max,
  said,
  onPick,
  onSend,
  onStart,
  onMic,
  noMic,
  onStop,
  onCancel,
  boxRef,
  children,
}: {
  t: PickerText;
  /** where the published list is, for when the server cannot be reached */
  src: string;
  /** a sentence is being read, or the plan is being opened: the box waits */
  busy: boolean;
  /** said instead of "Looking up your product…", and only if the wait lasts a quarter of a second */
  opening?: string;
  /** the saved answers are not read yet, or the page is moving on: the box is drawn but waits */
  off: boolean;
  /** what the microphone is doing, as the flow says */
  mic: "idle" | "listening" | "transcribing";
  /** seconds recorded so far, and the most a recording may run */
  seconds: number;
  max: number;
  /** the sentence just heard, shown in the box so the speaker sees what was understood */
  said: string;
  onPick: (product: SavedProduct) => void;
  onSend: (text: string) => void;
  onStart: () => void;
  onMic: () => void;
  noMic?: boolean; // the box is correcting one answer: no microphone here
  onStop: () => void;
  onCancel: () => void;
  boxRef: React.RefObject<HTMLTextAreaElement | null>;
  /** drawn between the box and the matches, so the list never moves it */
  children?: ReactNode;
}) {
  const [text, setText] = useState("");
  // The question, cycling through the languages people can answer in, while the box is empty.
  const [prompt, setPrompt] = useState(0);
  const [answer, setAnswer] = useState<Answer | null>(null);
  const [looking, setLooking] = useState(false);
  const [down, setDown] = useState(false);
  // Room is made once, on the person's own tap or keystroke, and then kept: the box for a spoken
  // sentence, half a screen for the matches. What arrives later lands in it and moves nothing.
  const [roomy, setRoomy] = useState(false);
  const [spoke, setSpoke] = useState(false);
  const sent = useRef({ searched: false, empty: false });
  const list = useRef<HTMLDivElement>(null);
  const enterWaits = useRef(false); // Enter was pressed while the matches were still on their way
  const offline = useRef<{ rows: Row[]; headings: Record<string, string> } | null>(null);

  useEffect(() => {
    if (said) setText(said.slice(0, MAX_CHARS));
  }, [said]);

  const query = text.trim().slice(0, 60);
  useEffect(() => {
    if (query.length < 2) {
      setAnswer(null);
      setLooking(false);
      return;
    }
    let live = true;
    setLooking(true);
    const timer = setTimeout(async () => {
      let res: Answer | null = null;
      try {
        const r = await fetch(`${apiBase()}/v1/deals/eu/lookup?q=${encodeURIComponent(query)}&words=1`);
        if (r.ok) res = await r.json();
      } catch {}
      // Without the server: the published list, matched on each line's words, its group's name, or its code.
      if (!res || !Array.isArray(res.products)) {
        res = null;
        try {
          offline.current ??= await (await fetch(src)).json();
          const d = offline.current!;
          const digits = query.replace(/[\s.]/g, "");
          const words = query.toLowerCase().split(/\s+/).filter(Boolean);
          // a line's own words are often only "Of cotton": the name of its group ("T-shirts, …") is matched with them
          const said = (x: Row) => `${d.headings[x[0].slice(0, 4)] ?? ""} ${x[1]}`.toLowerCase();
          const rows = /^\d+$/.test(digits) ? d.rows.filter((x) => x[0].startsWith(digits.slice(0, 6))) : d.rows.filter((x) => words.every((w) => said(x).includes(w)));
          const by6 = new Map<string, Product>();
          for (const [code, description] of rows) {
            const h = code.slice(0, 6);
            if (!by6.has(h) && by6.size >= SHOWN) continue;
            const p = by6.get(h) ?? { hs6: h, name: "", heading: d.headings[h.slice(0, 4)] ?? "", lines: [] };
            p.lines.push({ code, description });
            by6.set(h, p);
          }
          res = { by: by6.size ? "words" : "none", products: [...by6.values()] };
        } catch {}
      }
      if (!live) return;
      setDown(!res);
      setAnswer(res);
      setLooking(false);
    }, 350);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [query, src]);

  // Usage signals only: that a search happened, and that one came back empty. Never what was typed.
  useEffect(() => {
    if (!answer) return;
    if (!sent.current.searched) {
      sent.current.searched = true;
      track("lookup_searched", { id: "home" });
    }
    if (answer.products.length === 0 && !sent.current.empty) {
      sent.current.empty = true;
      track("lookup_empty", { id: "home" });
    }
  }, [answer]);

  useEffect(() => {
    const el = boxRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight, 220) + "px";
  }, [text, boxRef]);

  const idle = mic === "idle" && !busy && !off;
  const cycling = text === "" && mic === "idle" && !busy;
  useEffect(() => {
    if (!cycling) return;
    const id = setInterval(() => setPrompt((n) => (n + 1) % PROMPTS.length), 2600);
    return () => clearInterval(id);
  }, [cycling]);
  const shown = answer?.products.slice(0, SHOWN) ?? [];
  const loose = answer?.by === "any_word" || answer?.by === "meaning";

  // Enter in the box. Reading a sentence is a paid call, so one to three words that match products
  // do not ask for it: Enter goes to the first match instead. Enter on anything longer sends, and
  // the Send button always sends.
  function enter() {
    const fewWords = query.length >= 2 && query.split(/\s+/).length <= 3;
    const first = fewWords && !loose ? list.current?.querySelector("button") : null;
    if (first) first.focus();
    else onSend(text);
  }
  useEffect(() => {
    if (looking || !enterWaits.current) return;
    enterWaits.current = false;
    if (idle) enter();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [looking]);

  return (
    <div>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (idle) onSend(text);
        }}
        onClick={() => boxRef.current?.focus()}
        className="cursor-text rounded-3xl border-2 border-box-edge bg-surface p-[11px] shadow-box focus-within:outline-[3px] focus-within:outline-offset-2 focus-within:outline-focus"
      >
        <div className="relative">
          <textarea
            ref={boxRef}
            id="intake-box"
            value={text}
            rows={1}
            aria-label={t.label}
            aria-describedby="intake-hint"
            placeholder=""
            maxLength={MAX_CHARS}
            readOnly={!idle}
            autoComplete="off"
            enterKeyHint="send"
            onChange={(e) => {
              onStart();
              setRoomy(true);
              enterWaits.current = false;
              setText(e.target.value.slice(0, MAX_CHARS));
            }}
            onKeyDown={(e) => {
              // Enter acts, Shift+Enter makes a new line. Never while a keyboard is still composing a letter.
              if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                if (!idle) return;
                if (looking) enterWaits.current = true; // decided when the matches are here
                else enter();
              }
            }}
            // two lines tall from the first paint: the placeholder wraps on a phone, and the box must not grow when the script runs.
            // Four once the mic was tapped, for the sentence that will be written into it.
            className={`block w-full resize-none bg-transparent px-2 py-2 text-lg leading-7 text-ink placeholder:text-muted ${spoke ? "min-h-32" : "min-h-[4.5rem]"}`}
            style={{ outline: "none" }}
          />
          {cycling && (
            <span aria-hidden="true" className="pointer-events-none absolute inset-x-2 top-2 block text-lg leading-7 text-muted">
              <span key={prompt} lang={PROMPTS[prompt].lang} dir={PROMPTS[prompt].rtl ? "rtl" : "ltr"} className="prompt-in line-clamp-2 block">
                {prompt === 0 ? t.placeholder : PROMPTS[prompt].text}
              </span>
            </span>
          )}
          {mic !== "idle" && (
            <div className="pointer-events-none absolute inset-x-2 top-2 flex items-center gap-2.5 bg-surface text-lg leading-7 text-ink" role="status" data-mic={mic}>
              {mic === "listening" ? (
                <>
                  <span aria-hidden="true" className="size-3 shrink-0 animate-pulse rounded-full bg-warn" />
                  <span>{t.listening}</span>
                  {/* not read out: a screen reader would say every second */}
                  <span aria-hidden="true" className="tabular-nums text-muted">
                    0:{String(seconds).padStart(2, "0")} / 0:{String(max).padStart(2, "0")}
                  </span>
                </>
              ) : (
                <span className="text-muted">{t.writing}</span>
              )}
            </div>
          )}
        </div>

        <div className="mt-1 flex items-center justify-end gap-2">
          {mic !== "idle" && (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onCancel();
              }}
              className="min-h-12 shrink-0 px-3 font-semibold text-accent underline underline-offset-4"
            >
              {t.cancel}
            </button>
          )}
          {mic === "listening" ? (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onStop();
              }}
              aria-label={t.stop}
              className="flex size-12 shrink-0 items-center justify-center rounded-full bg-warn text-surface"
            >
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="currentColor">
                <rect x="6" y="6" width="12" height="12" rx="2" />
              </svg>
            </button>
          ) : noMic ? null : (
            <button
              type="button"
              disabled={!idle}
              onClick={(e) => {
                e.stopPropagation();
                onStart();
                setText(""); // the person chose to say it: what was typed gives way to what is heard
                setRoomy(true);
                setSpoke(true);
                onMic();
              }}
              aria-label={t.speak}
              className="flex size-12 shrink-0 items-center justify-center rounded-full bg-tint text-tint-ink ring-[1.5px] ring-inset ring-accent transition-transform duration-75 active:scale-95 disabled:opacity-60"
            >
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <rect x="9" y="3" width="6" height="11" rx="3" />
                <path d="M5 11a7 7 0 0 0 14 0M12 18v3" />
              </svg>
            </button>
          )}
          <button type="submit" disabled={!idle || text.trim() === ""} data-cta="home_send" className="btn shrink-0 rounded-full px-6">
            {busy && <span aria-hidden="true" className="size-4 animate-spin rounded-full border-2 border-current border-t-transparent" />}
            {t.send}
          </button>
        </div>
      </form>
      <p id="intake-hint" className="mt-2 px-1 text-sm text-muted">
        {t.hint}
      </p>

      {children}

      {/* Half a screen is kept for the list while there is something to look up, so the page below it
          moves once, on the keystroke, and not again when the matches land. */}
      <div ref={list} aria-live="polite" aria-busy={looking || busy} data-matches data-by={answer?.by ?? ""} className={roomy || query.length >= 2 || busy ? "min-h-[50svh]" : ""}>
        {busy ? (
          <p className={`mt-4 text-muted ${opening ? "after-wait" : ""}`} role="status" data-opening={opening ? "" : undefined}>
            {opening || t.thinking}
          </p>
        ) : query.length < 2 || (!answer && !down) ? null : down ? (
          <p className="mt-4 rounded-2xl bg-soft p-4 font-semibold">{t.listDown}</p>
        ) : shown.length === 0 ? (
          <p className="mt-4 rounded-2xl bg-soft p-4">{t.noMatch}</p>
        ) : (
          <>
            <h2 className="mt-5 font-semibold">{loose ? t.loose : t.pickTitle}</h2>
            <ul className="mt-2 space-y-2">
              {shown.map((p) => (
                <li key={p.hs6}>
                  <button
                    type="button"
                    data-product={p.hs6}
                    data-cta="home_pick"
                    onClick={() => {
                      onStart();
                      onPick({ name: safeName(nameOf(p)), hs6: p.hs6 });
                    }}
                    className="card flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left transition-transform duration-75 active:scale-[0.985]"
                  >
                    <span className="min-w-0 flex-1">
                      <span className="block font-semibold">{nameOf(p) || spaced(p.hs6)}</span>
                      <span className="block text-sm text-muted">
                        {t.code}: <span className="font-mono tracking-wide">{spaced(p.hs6)}</span>
                      </span>
                    </span>
                    <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M9 6l6 6-6 6" />
                    </svg>
                  </button>
                </li>
              ))}
            </ul>
          </>
        )}
      </div>
    </div>
  );
}
