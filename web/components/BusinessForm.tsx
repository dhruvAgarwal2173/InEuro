"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { FORMS, readNumber, type Form } from "@/lib/businessForm";
import { setProfile, useProfile } from "@/lib/profile";

export interface FormText {
  title: string;
  lead: string;
  forms: Record<Form, string>;
  notSure: string;
  numberLabel: string;
  numberHint: string;
  read: string;
  privacy: string;
  badShape: string;
  badCheck: string;
  readOne: string;
  readFirm: string;
  readCompany: string;
  yours: string;
  change: string;
  notes: Record<Form, string[]>;
  same: string;
  papers: string;
  general: string;
}

const chip = "inline-flex min-h-12 items-center rounded-full border-[1.5px] border-edge bg-surface px-[1.125rem] text-left font-semibold shadow-[0_2px_0_var(--line)] hover:border-accent";
const quiet = "min-h-11 font-semibold text-accent underline underline-offset-4";
const box = "mt-1 block min-h-12 w-full rounded-xl border border-edge bg-bg px-3 font-mono text-lg tracking-wider";

// The legal form of the business, on the plan. The owner picks it, or it is read from a GST number
// or PAN typed here. The number stays in this component's memory until it is read and is then
// dropped: it is not stored, sent or tracked. Only the form is kept, on the device (lib/profile.ts).
export default function BusinessForm({ lang, t }: { lang: string; t: FormText }) {
  const form = useProfile().form;
  const [picking, setPicking] = useState(false);
  const [number, setNumber] = useState("");
  const [bad, setBad] = useState<"shape" | "check" | null>(null);
  /** The forms the number read allows, when it allows more than one. */
  const [fits, setFits] = useState<readonly Form[] | null>(null);

  const choose = (f: Form) => {
    setProfile({ form: f });
    setPicking(false);
    setNumber("");
    setBad(null);
    setFits(null);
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

  const chips = (list: readonly Form[]) => (
    <div className="mt-3 flex flex-wrap gap-2">
      {list.map((f) => (
        <button key={f} type="button" onClick={() => choose(f)} className={chip} data-form-choice={f}>
          {t.forms[f]}
        </button>
      ))}
    </div>
  );

  return (
    <section aria-labelledby="business-form" className="card mt-6 p-5" data-form={form && !picking ? form : "ask"}>
      <h3 id="business-form" className="text-lg font-bold">
        {form && !picking ? t.yours.replace("{form}", t.forms[form]) : t.title}
      </h3>

      {form && !picking ? (
        <>
          <ul className="mt-3 list-disc space-y-2 pl-5">
            {t.notes[form].map((x) => (
              <li key={x}>{x}</li>
            ))}
          </ul>
          <p className="mt-3">{t.same}</p>
          <p className="mt-3 flex flex-wrap items-center gap-x-5">
            <Link href={`/${lang}/guides/iec-application/`} className={`inline-flex items-center ${quiet}`}>
              {t.papers}
            </Link>
            <button type="button" onClick={() => setPicking(true)} className={quiet} data-form-change>
              {t.change}
            </button>
          </p>
          <p className="mt-2 text-sm text-muted">{t.general}</p>
        </>
      ) : (
        <>
          <p className="mt-2">{t.lead}</p>
          {fits ? (
            <div role="status">
              <p className="mt-3 font-semibold">{fits.includes("llp") ? t.readFirm : t.readCompany}</p>
              {chips(fits)}
            </div>
          ) : (
            chips(FORMS)
          )}
          <details className="mt-4" data-form-number>
            <summary className={`cursor-pointer ${quiet}`}>{t.notSure}</summary>
            <form onSubmit={read} className="mt-3 max-w-md">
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
                  className={box}
                />
              </label>
              <p id="business-form-hint" className="mt-1 text-sm text-muted">
                {t.numberHint} {t.privacy}
              </p>
              {bad && (
                <p role="alert" className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn">
                  {bad === "check" ? t.badCheck : t.badShape}
                </p>
              )}
              <button type="submit" disabled={!number.trim()} className="btn mt-3">
                {t.read}
              </button>
            </form>
          </details>
        </>
      )}
    </section>
  );
}
