"use client";

import { useRef, useState, type FormEvent } from "react";
import { apiBase } from "@/lib/api";

export type RelayKind = "drug-licence" | "udyam";

export interface RelayText {
  codeLabel: string;
  codeWhy: string;
  pictureAlt: string;
  newPicture: string;
  loading: string;
  submit: string;
  checking: string;
  privacy: string;
  wrongCode: string;
  expired: string;
  found: string;
  name: string;
  number: string;
  type: string;
  status: string;
  valid: string;
  issued: string;
  notFound: string;
  spelling: string;
  unreadable: string;
  unavailable: string;
  another: string;
  retry: string;
  newTab: string;
  kinds: Record<RelayKind, { begin: string; numberLabel: string; numberHint: string; badNumber: string }>;
  udyam: { title: string; lead: string; openSite: string };
}

// What the server sends back (server/internal/lookup). The values are the official site's own words.
interface Answer {
  result: "found" | "not_found" | "wrong_code" | "expired" | "unreadable" | "unavailable" | "again";
  name?: string;
  number?: string;
  type?: string;
  status?: string;
  valid?: string;
  issued?: string;
  picture?: string;
  id?: string;
}

/** The Udyam site's own lookup, offered when ours cannot give an answer. */
export const UDYAM_SITE = "https://udyamregistration.gov.in/Udyam_Verify.aspx";

// The shapes the two official forms accept, as the server checks them.
const shape: Record<RelayKind, RegExp> = {
  "drug-licence": /^[a-zA-Z0-9?$@#()'!,+\-=_:.*%\s]{2,60}$/,
  udyam: /^UDYAM-[A-Z]{2}-[0-9]{2}-[0-9]{7}$/,
};

const quiet = "min-h-11 font-semibold text-accent underline underline-offset-4";
const solid = "flex min-h-12 w-fit items-center gap-2 rounded-xl bg-accent px-4 font-semibold text-accent-ink disabled:opacity-60";
const box = "mt-1 block min-h-12 w-full rounded-xl border border-edge bg-bg px-3 text-lg";

// A lookup on an official site, run from this page: a drug licence on the national drugs licensing
// portal, or a Udyam number on the MSME registration site. Both sites protect their form with a
// picture code. The server fetches the picture, the visitor reads and types it, and the server
// submits the official form once. Nothing is saved: the number, the picture and the answer live
// in this component's memory and are gone on reload.
export default function RelayCheck({ kind, t, official }: { kind: RelayKind; t: RelayText; official: { label: string; url: string } }) {
  const k = t.kinds[kind];
  const [at, setAt] = useState<"closed" | "form" | "down" | "answer">("closed");
  const visit = useRef(""); // id of our visit to the official form
  const [picture, setPicture] = useState("");
  const [number, setNumber] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState(""); // a problem the visitor can fix
  const [answer, setAnswer] = useState<Answer | null>(null);

  const post = async (path: string, body: unknown): Promise<Answer> => {
    const res = await fetch(`${apiBase()}/v1/lookup/${kind}/${path}`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
    if (!res.ok) throw new Error(String(res.status));
    return res.json();
  };
  const start = async (why = "") => {
    setAt("form");
    setNote(why);
    setCode("");
    setPicture("");
    setAnswer(null);
    setBusy(true);
    try {
      const r = await post("start", {});
      if (r.id && r.picture) {
        visit.current = r.id;
        setPicture(r.picture);
      } else setAt("down");
    } catch {
      setAt("down");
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
      else setAt("down");
    } catch {
      setAt("down");
    }
    setBusy(false);
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const typed = kind === "udyam" ? number.trim().toUpperCase() : number.trim();
    if (!shape[kind].test(typed)) return setNote(k.badNumber);
    setNote("");
    setBusy(true);
    try {
      const r = await post("check", { id: visit.current, number: typed, code: code.trim() });
      if (r.result === "found" || r.result === "not_found" || r.result === "unreadable") {
        setAnswer(r);
        setAt("answer");
      } else if (r.result === "wrong_code" && r.picture) {
        setPicture(r.picture);
        setCode("");
        setNote(t.wrongCode);
      } else if (r.result === "expired") return start(t.expired);
      else setAt("down");
    } catch {
      setAt("down");
    }
    setBusy(false);
  };

  const site = (
    <a href={official.url} target="_blank" rel="noopener noreferrer" data-cta={`relay_site_${kind}`} className={`mt-3 ${solid}`}>
      <span>
        {official.label} <span className="font-normal">{t.newTab}</span>
      </span>
    </a>
  );
  const rows: [string, string | undefined][] = answer ? [[t.name, answer.name], [t.number, answer.number], [t.type, answer.type], [t.status, answer.status], [t.valid, answer.valid], [t.issued, answer.issued]] : [];

  return (
    <div data-relay={kind} data-relay-at={at === "answer" ? answer?.result : at}>
      {at === "closed" && (
        <button type="button" onClick={() => start()} data-cta={`relay_begin_${kind}`} className={quiet}>
          {k.begin}
        </button>
      )}

      {at === "down" && (
        <>
          <p className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn">{t.unavailable}</p>
          {site}
          <button type="button" onClick={() => start()} className={`mt-2 block ${quiet}`}>
            {t.retry}
          </button>
        </>
      )}

      {at === "form" && (
        <form onSubmit={submit} className="mt-3" noValidate>
          <label className="block font-semibold">
            {k.numberLabel}
            <input
              value={number}
              onChange={(e) => setNumber(kind === "udyam" ? e.target.value.toUpperCase() : e.target.value)}
              maxLength={kind === "udyam" ? 19 : 60}
              autoCapitalize="characters"
              autoComplete="off"
              spellCheck={false}
              className={`${box} font-mono tracking-wider`}
              name="number"
            />
          </label>
          <p className="mt-1 text-sm text-muted">{k.numberHint}</p>
          <label className="mt-4 block font-semibold" htmlFor={`relay-code-${kind}`}>
            {t.codeLabel}
          </label>
          <div className="mt-2 flex min-h-16 items-center gap-3">
            {picture ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={picture} alt={t.pictureAlt} className="h-14 w-auto rounded-lg border border-line bg-white" />
            ) : (
              <span className="text-muted">{t.loading}…</span>
            )}
          </div>
          <input id={`relay-code-${kind}`} value={code} onChange={(e) => setCode(e.target.value)} maxLength={10} autoCapitalize="none" autoComplete="off" autoCorrect="off" spellCheck={false} className={`${box} font-mono tracking-wider`} name="code" />
          <button type="button" onClick={another} disabled={busy || !picture} className={`mt-1 block ${quiet} disabled:opacity-60`}>
            {t.newPicture}
          </button>
          <p className="text-sm text-muted">{t.codeWhy}</p>
          <p role="alert" className={note ? "mt-3 rounded-xl bg-warn-bg px-4 py-3 text-warn" : "sr-only"}>
            {note}
          </p>
          <button type="submit" disabled={busy || !picture || !number.trim() || !code.trim()} data-cta={`relay_check_${kind}`} className={`mt-4 ${solid}`}>
            {busy && picture ? `${t.checking}…` : t.submit}
          </button>
          <p className="mt-3 text-sm text-muted">{t.privacy}</p>
        </form>
      )}

      {at === "answer" && answer && (
        <>
          {answer.result === "found" && (
            <>
              <p className="mt-3 font-semibold">{t.found}</p>
              <dl className="mt-2 space-y-1 rounded-xl bg-soft p-3">
                {rows.map(
                  ([label, value]) =>
                    value && (
                      <div key={label} className="flex flex-wrap gap-x-2">
                        <dt className="text-muted">{label}:</dt>
                        <dd className="font-semibold break-words">{value}</dd>
                      </div>
                    ),
                )}
              </dl>
            </>
          )}
          {answer.result === "not_found" && (
            <>
              <p className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn">{t.notFound}</p>
              <p className="mt-3">{t.spelling}</p>
            </>
          )}
          {answer.result === "unreadable" && (
            <>
              <p className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn">{t.unreadable}</p>
              {site}
            </>
          )}
          <button type="button" onClick={() => start()} className={`mt-2 block ${quiet}`}>
            {t.another}
          </button>
        </>
      )}
    </div>
  );
}
