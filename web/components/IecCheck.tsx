"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Rich } from "@/components/Rich";
import { apiBase } from "@/lib/api";
import { readProfile, setProfile, useProfile } from "@/lib/profile";

export interface IecText {
  title: string;
  leadScheme: string;
  leadExporting: string;
  begin: string;
  noIec: string;
  iecLabel: string;
  iecHint: string;
  firmLabel: string;
  firmHint: string;
  codeLabel: string;
  codeWhy: string;
  pictureAlt: string;
  newPicture: string;
  loading: string;
  submit: string;
  checking: string;
  privacy: string;
  badIec: string;
  badFirm: string;
  wrongCode: string;
  expired: string;
  active: string;
  activeScheme: string;
  firm: string;
  issued: string;
  statusIs: string;
  del: string;
  checkedOn: string;
  again: string;
  notActive: string;
  hadOne: string;
  notFound: string;
  spelling: string;
  none: string;
  apply: string;
  applyGuide: string;
  applySite: string;
  appliedTitle: string;
  applied: string[];
  unavailable: string;
  openLookup: string;
  haveOne: string;
}

// What the server sends back (server/internal/iec).
interface Answer {
  result: "found" | "not_found" | "wrong_code" | "expired" | "unreadable" | "unavailable" | "again";
  status?: string;
  active?: boolean;
  firm?: string;
  issued?: string;
  del?: string;
  picture?: string;
}

// DGFT's own lookup, offered when ours cannot reach it. The spelling "ice" in the address is DGFT's.
const LOOKUP = "https://www.dgft.gov.in/CP/?opt=view-any-ice";
const DGFT = "https://www.dgft.gov.in/CP/";

const quiet = "min-h-11 font-semibold text-accent underline underline-offset-4";
const solid = "flex min-h-12 w-fit items-center gap-2 rounded-xl bg-accent px-4 font-semibold text-accent-ink disabled:opacity-60";
const box = "mt-1 block min-h-12 w-full rounded-xl border border-line bg-bg px-3 text-lg";
const arrow = (
  <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
    <path d="M5 12h14M13 6l6 6-6 6" />
  </svg>
);
const out = (
  <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
    <path d="M14 5h5v5M19 5l-8 8M11 7H6v11h11v-5" />
  </svg>
);

async function post(path: string, body: unknown): Promise<Answer & { mode?: string; id?: string }> {
  const res = await fetch(apiBase() + "/v1/iec/" + path, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
  if (!res.ok) throw new Error(String(res.status));
  return res.json();
}

// "Check your IEC": the visitor types their export number here and we ask DGFT whether it is active.
// DGFT protects its lookup with a picture code, which the visitor reads; with the official API
// configured on the server there is no picture. The number and firm name are never kept: only the
// outcome is remembered, in this browser, so every page knows it (lib/profile).
//
//   place "scheme"  on a scheme that asks for an IEC: always shown
//   place "prompt"  anywhere else: shown once the visitor has said they export, or has used the check
//   says            what the page knows about the visitor (the steps they chose, or what search understood);
//                   it is kept only if the visitor has not already said whether they export
export default function IecCheck({ lang, locale, t, place, says }: { lang: string; locale: string; t: IecText; place: "scheme" | "prompt"; says?: "yes" | "no" }) {
  const p = useProfile();
  const [open, setOpen] = useState(false); // the form is showing
  const [mode, setMode] = useState<"picture" | "direct" | "">("");
  const visit = useRef(""); // id of our visit to DGFT's form
  const [picture, setPicture] = useState("");
  const [iec, setIec] = useState("");
  const [firm, setFirm] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState(""); // a problem the visitor can fix
  const [down, setDown] = useState(false); // DGFT cannot be reached through us
  const [found, setFound] = useState<Answer | null>(null); // details of the last lookup; gone on reload

  // What the page knows fills the answer only when the visitor has not given one (the plan asks it directly).
  useEffect(() => {
    if (says && !readProfile().stage) setProfile({ stage: says === "yes" ? "exporting" : "not_exporting" });
  }, [says]);

  if (place === "prompt" && !p.iec && p.stage !== "exporting") return null;

  const start = async (why = "") => {
    setOpen(true);
    setDown(false);
    setNote(why);
    setCode("");
    setPicture("");
    setBusy(true);
    try {
      const r = await post("start", {});
      if (r.mode === "direct") setMode("direct");
      else if (r.mode === "picture" && r.id && r.picture) {
        visit.current = r.id;
        setMode("picture");
        setPicture(r.picture);
      } else setDown(true);
    } catch {
      setDown(true);
    }
    setBusy(false);
  };
  const another = async () => {
    setBusy(true);
    try {
      const r = await post("again", { id: visit.current });
      if (r.picture) {
        setPicture(r.picture);
        setCode("");
      } else if (r.result === "expired") return start();
      else setDown(true);
    } catch {
      setDown(true);
    }
    setBusy(false);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!/^[A-Za-z0-9]{10}$/.test(iec.trim())) return setNote(t.badIec);
    if (mode === "picture" && firm.trim().length < 3) return setNote(t.badFirm);
    setNote("");
    setBusy(true);
    try {
      const r = await post("check", { id: visit.current, iec: iec.trim(), firm: firm.trim(), code: code.trim() });
      if (r.result === "found" || r.result === "not_found") {
        setFound(r);
        setOpen(false);
        setProfile({ iec: r.result === "found" && r.active ? "active" : "problem", checked: new Date().toLocaleDateString("en-CA") });
        if (r.picture) setPicture(r.picture);
        setCode("");
      } else if (r.result === "wrong_code" && r.picture) {
        setPicture(r.picture);
        setCode("");
        setNote(t.wrongCode);
      } else if (r.result === "expired") return start(t.expired);
      else setDown(true);
    } catch {
      setDown(true);
    }
    setBusy(false);
  };

  const at = open ? "form" : p.iec === "none" || p.iec === "active" || p.iec === "problem" ? p.iec : "start"; // an answer saved by an older version counts as none
  const checked = p.checked && new Intl.DateTimeFormat(locale, { day: "numeric", month: "short", year: "numeric" }).format(new Date(p.checked + "T00:00:00"));
  const lead = place === "scheme" ? t.leadScheme : t.leadExporting;
  const applying = (
    <>
      <p className="mt-3">
        <Rich text={t.apply} />
      </p>
      <Link href={`/${lang}/guides/iec-application/`} data-cta="iec_guide" className={`mt-4 ${solid}`}>
        {t.applyGuide}
        {arrow}
      </Link>
      <a href={DGFT} target="_blank" rel="noopener noreferrer" data-cta="iec_apply_site" className={`mt-2 flex w-fit items-center gap-1.5 ${quiet}`}>
        {t.applySite}
        {out}
      </a>
      <details className="group mt-3 border-t border-line">
        <summary className="flex min-h-12 cursor-pointer list-none items-center justify-between gap-3 font-semibold [&::-webkit-details-marker]:hidden">
          {t.appliedTitle}
          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-muted transition-transform group-open:rotate-180" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M6 9l6 6 6-6" />
          </svg>
        </summary>
        <ul className="list-disc space-y-2 pb-2 pl-5">
          {t.applied.map((x) => (
            <li key={x}>
              <Rich text={x} />
            </li>
          ))}
        </ul>
      </details>
    </>
  );

  return (
    <section aria-labelledby="iec-check" className="mt-6 rounded-2xl border border-line bg-surface p-5" data-iec={at}>
      <h2 id="iec-check" className="text-lg font-bold">
        {t.title}
      </h2>

      {at === "start" && (
        <>
          <p className="mt-2">{lead}</p>
          <button type="button" onClick={() => start()} data-cta="iec_begin" className={`mt-4 ${solid}`}>
            {t.begin}
            {arrow}
          </button>
          <button type="button" onClick={() => setProfile({ iec: "none", checked: undefined })} data-cta="iec_none" className={`mt-2 block ${quiet}`}>
            {t.noIec}
          </button>
        </>
      )}

      {at === "form" && down && (
        <>
          <p className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn">{t.unavailable}</p>
          <a href={LOOKUP} target="_blank" rel="noopener noreferrer" data-cta="iec_open_lookup" className={`mt-4 ${solid}`}>
            {t.openLookup}
            {out}
          </a>
          <button type="button" onClick={() => start()} className={`mt-2 block ${quiet}`}>
            {t.again}
          </button>
        </>
      )}

      {at === "form" && !down && (
        <form onSubmit={submit} className="mt-3" noValidate>
          <label className="block font-semibold">
            {t.iecLabel}
            <input value={iec} onChange={(e) => setIec(e.target.value.toUpperCase())} maxLength={10} autoCapitalize="characters" autoComplete="off" spellCheck={false} className={`${box} font-mono tracking-wider`} name="iec" />
          </label>
          <p className="mt-1 text-sm text-muted">{t.iecHint}</p>
          {mode !== "direct" && (
            <>
              <label className="mt-4 block font-semibold">
                {t.firmLabel}
                <input value={firm} onChange={(e) => setFirm(e.target.value)} maxLength={120} autoComplete="organization" className={box} name="firm" />
              </label>
              <p className="mt-1 text-sm text-muted">{t.firmHint}</p>
              <label className="mt-4 block font-semibold" htmlFor="iec-code">
                {t.codeLabel}
              </label>
              <div className="mt-2 flex min-h-16 items-center gap-3">
                {picture ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img src={picture} alt={t.pictureAlt} width={250} height={60} className="h-14 w-auto rounded-lg border border-line bg-white" />
                ) : (
                  <span className="text-muted">{t.loading}…</span>
                )}
              </div>
              <input id="iec-code" value={code} onChange={(e) => setCode(e.target.value)} maxLength={8} autoCapitalize="none" autoComplete="off" autoCorrect="off" spellCheck={false} className={`${box} font-mono tracking-wider`} name="code" />
              <button type="button" onClick={another} disabled={busy || !picture} className={`mt-1 block ${quiet} disabled:opacity-60`}>
                {t.newPicture}
              </button>
              <p className="text-sm text-muted">{t.codeWhy}</p>
            </>
          )}
          <p role="alert" className={note ? "mt-3 rounded-xl bg-warn-bg px-4 py-3 text-warn" : "sr-only"}>
            {note}
          </p>
          <button type="submit" disabled={busy || (mode !== "direct" && (!picture || !code.trim()))} data-cta="iec_check" className={`mt-4 ${solid}`}>
            {busy && picture ? `${t.checking}…` : t.submit}
            {arrow}
          </button>
          <p className="mt-3 text-sm text-muted">{t.privacy}</p>
        </form>
      )}

      {at === "active" && (
        <>
          <p className="mt-3 flex gap-2.5 rounded-xl bg-ok-bg p-3 font-semibold text-ok">
            <svg aria-hidden="true" viewBox="0 0 24 24" className="mt-0.5 size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M5 12.5l4.5 4.5L19 7.5" />
            </svg>
            <span>
              {t.active}
              {checked && (
                <span className="block font-normal">
                  {t.checkedOn} {checked}
                </span>
              )}
            </span>
          </p>
          {found?.result === "found" && (
            <dl className="mt-3 space-y-1">
              {found.firm && (
                <div className="flex gap-2">
                  <dt className="text-muted">{t.firm}:</dt>
                  <dd className="font-semibold">{found.firm}</dd>
                </div>
              )}
              {found.issued && (
                <div className="flex gap-2">
                  <dt className="text-muted">{t.issued}:</dt>
                  <dd className="font-semibold">{found.issued}</dd>
                </div>
              )}
            </dl>
          )}
          {found?.del && found.del.toUpperCase() !== "N" && <p className="mt-3 rounded-xl bg-warn-bg p-3 text-warn">{t.del}</p>}
          {place === "scheme" && <p className="mt-3">{t.activeScheme}</p>}
          <button type="button" onClick={() => start()} className={`mt-2 block ${quiet}`}>
            {t.again}
          </button>
        </>
      )}

      {at === "problem" && (
        <>
          <p className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn">
            {found?.result === "not_found" ? t.notFound : t.notActive}
            {found?.result === "found" && found.status && (
              <span className="block font-normal">
                {t.statusIs} “{found.status}”{found.firm ? ` (${found.firm})` : ""}
              </span>
            )}
          </p>
          {found?.result === "not_found" ? <p className="mt-3">{t.spelling}</p> : <p className="mt-3">{t.hadOne}</p>}
          <button type="button" onClick={() => start()} className={`mt-1 block ${quiet}`}>
            {t.again}
          </button>
          {found?.result !== "found" && applying}
        </>
      )}

      {at === "none" && (
        <>
          <p className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn">{t.none}</p>
          {applying}
          <button type="button" onClick={() => start()} className={`mt-2 block ${quiet}`}>
            {t.haveOne}
          </button>
        </>
      )}
    </section>
  );
}
