"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent, type MouseEvent } from "react";
import { readNumber, searchForms, type Form } from "@/lib/businessForm";
import { setProfile, useProfile } from "@/lib/profile";

export interface FormText {
  ask: string;
  title: string;
  lead: string;
  forms: Record<Form, string>;
  numberLabel: string;
  numberHint: string;
  read: string;
  privacy: string;
  badShape: string;
  badCheck: string;
  readFirm: string;
  readCompany: string;
  yours: string;
  change: string;
  close: string;
  orChoose: string;
  search: string;
  searchHint: string;
  noMatch: string;
  notes: Record<Form, string[]>;
  same: string;
  papers: string;
  general: string;
}

const quiet = "min-h-11 font-semibold text-accent underline underline-offset-4";
const box = "mt-1 block min-h-12 w-full rounded-xl sm:max-w-sm border border-edge bg-bg px-3";
const row = "flex min-h-12 w-full items-center sm:max-w-sm rounded-xl border border-edge bg-surface px-4 py-2 text-left font-semibold hover:border-accent";

// The legal form of the business, on the plan: one sentence that opens a dialog. In the dialog the
// owner types a GST number or PAN, or picks the form from a list that can be searched. The number
// stays in this component's memory until it is read and is then dropped: it is not stored, sent or
// tracked. Only the form is kept, on the device (lib/profile.ts).
export default function BusinessForm({ lang, t }: { lang: string; t: FormText }) {
  const form = useProfile().form;
  const dialog = useRef<HTMLDialogElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const pressed = useRef<EventTarget | null>(null);
  const [changing, setChanging] = useState(false);
  const [number, setNumber] = useState("");
  const [bad, setBad] = useState<"shape" | "check" | null>(null);
  /** The forms the number read allows, when it allows more than one. */
  const [fits, setFits] = useState<readonly Form[] | null>(null);
  const [query, setQuery] = useState("");

  const known = form && !changing ? form : null;
  const reset = () => {
    setChanging(false);
    setNumber("");
    setBad(null);
    setFits(null);
    setQuery("");
  };
  const choose = (f: Form) => {
    setProfile({ form: f });
    reset();
  };
  const read = (e: FormEvent) => {
    e.preventDefault();
    const r = readNumber(number);
    setNumber(""); // read once, then gone
    if (!r.ok) {
      setFits(null);
      setBad(r.why === "check" ? "check" : "shape");
      return;
    }
    setBad(null);
    if (r.fits.length === 1) choose(r.fits[0]);
    else setFits(r.fits);
  };

  // When the dialog moves between asking and showing, the button that was pressed is gone: put focus on the heading.
  const seen = useRef(known);
  useEffect(() => {
    if (seen.current !== known && dialog.current?.open) heading.current?.focus();
    seen.current = known;
  }, [known]);

  // A press that both starts and ends on the backdrop closes the dialog. A drag out of a text box does not.
  const backdrop = (e: MouseEvent<HTMLDialogElement>) => {
    if (e.target === dialog.current && pressed.current === dialog.current) dialog.current.close();
  };

  const choices = (list: readonly Form[]) => (
    <ul className="mt-3 space-y-2">
      {list.map((f) => (
        <li key={f}>
          <button type="button" onClick={() => choose(f)} className={row} data-form-choice={f}>
            {t.forms[f]}
          </button>
        </li>
      ))}
    </ul>
  );
  const found = searchForms(query, t.forms);

  return (
    <div className="mt-6" data-form={form ?? "ask"}>
      <button
        type="button"
        onClick={() => dialog.current?.showModal()}
        aria-haspopup="dialog"
        className="card flex min-h-11 w-full items-center justify-between gap-3 px-5 py-3 text-left font-semibold"
        data-form-open
      >
        <span className="text-accent underline underline-offset-4">{form ? t.yours.replace("{form}", t.forms[form]) : t.ask}</span>
        <span aria-hidden="true" className="text-xl leading-none text-accent">
          ›
        </span>
      </button>

      <dialog
        ref={dialog}
        aria-labelledby="business-form"
        onClose={reset}
        onMouseDown={(e) => (pressed.current = e.target)}
        onClick={backdrop}
        className="form-dialog"
        data-form-dialog={known ? "known" : "ask"}
      >
        <div className="p-5">
          <div className="flex items-start justify-between gap-3">
            <h2 id="business-form" ref={heading} tabIndex={-1} className="text-lg font-bold outline-none">
              {known ? t.yours.replace("{form}", t.forms[known]) : t.title}
            </h2>
            <button type="button" onClick={() => dialog.current?.close()} className={`-mt-2 shrink-0 ${quiet}`} data-form-close>
              {t.close}
            </button>
          </div>

          {known ? (
            <div data-form-notes>
              <ul className="mt-3 list-disc space-y-2 pl-5">
                {t.notes[known].map((x) => (
                  <li key={x}>{x}</li>
                ))}
              </ul>
              <p className="mt-3">{t.same}</p>
              <p className="mt-3 flex flex-wrap items-center gap-x-5">
                <Link href={`/${lang}/guides/iec-application/`} className={`inline-flex items-center ${quiet}`}>
                  {t.papers}
                </Link>
                <button type="button" onClick={() => setChanging(true)} className={quiet} data-form-change>
                  {t.change}
                </button>
              </p>
              <p className="mt-2 text-sm text-muted">{t.general}</p>
            </div>
          ) : (
            <>
              <p className="mt-2">{t.lead}</p>
              <form onSubmit={read} className="mt-4" data-form-number>
                <label className="block font-semibold">
                  {t.numberLabel}
                  <input
                    value={number}
                    onChange={(e) => setNumber(e.target.value.toUpperCase())}
                    maxLength={20}
                    autoCapitalize="characters"
                    autoComplete="off"
                    autoCorrect="off"
                    spellCheck={false}
                    aria-describedby="business-form-hint"
                    className={`${box} font-mono text-lg tracking-wider`}
                  />
                </label>
                <p id="business-form-hint" className="mt-1 text-sm text-muted">
                  {t.numberHint} {t.privacy}
                </p>
                {bad && (
                  <p role="alert" className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn" data-form-error={bad}>
                    {bad === "check" ? t.badCheck : t.badShape}
                  </p>
                )}
                <button type="submit" disabled={!number.trim()} className="btn mt-3">
                  {t.read}
                </button>
              </form>

              {fits ? (
                <div role="status" className="mt-5 border-t border-line pt-4" data-form-narrowed>
                  <p className="font-semibold">{fits.includes("llp") ? t.readFirm : t.readCompany}</p>
                  {choices(fits)}
                </div>
              ) : (
                <div className="mt-5 border-t border-line pt-4" data-form-list>
                  <p className="font-semibold text-muted">{t.orChoose}</p>
                  <label className="mt-3 block text-sm font-semibold">
                    {t.search}
                    <input
                      type="search"
                      value={query}
                      onChange={(e) => setQuery(e.target.value)}
                      placeholder={t.searchHint}
                      autoComplete="off"
                      enterKeyHint="search"
                      className={`${box} text-base font-normal`}
                      data-form-search
                    />
                  </label>
                  <div role="status">
                    {found.length ? (
                      choices(found)
                    ) : (
                      <p className="mt-3" data-form-none>
                        {t.noMatch}
                      </p>
                    )}
                  </div>
                </div>
              )}
            </>
          )}
        </div>
      </dialog>
    </div>
  );
}
