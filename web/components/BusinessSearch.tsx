"use client";

import Link from "next/link";
import IecCheck, { type IecText } from "@/components/IecCheck";
import { dutyRange, euros } from "@/lib/money";
import { PROMPTS } from "@/lib/prompts";
import { useEffect, useRef, useState } from "react";
import StatusBadge from "@/components/StatusBadge";
import type { Status } from "@/lib/catalog";
import { track } from "@/lib/track";

import { apiBase } from "@/lib/api";
import { KEYS, base } from "@/lib/paths";
import { defaultTimes, listen as watchVoice, type VoiceTimes } from "@/lib/listen";
const MAX_SECONDS = 30; // the longest clip the speech service takes in one go
const MAX_CHARS = 1200;
const SAVED = KEYS.intake; // kept for this browser tab only


// Each language's own name for itself, shown on the button that switches to it.
const OWN_NAME: Record<string, string> = {
  hi: "हिन्दी", bn: "বাংলা", mr: "मराठी", te: "తెలుగు", ta: "தமிழ்", gu: "ગુજરાતી", ur: "اردو", kn: "ಕನ್ನಡ", od: "ଓଡ଼ିଆ", ml: "മലയാളം",
  pa: "ਪੰਜਾਬੀ", as: "অসমীয়া", mni: "ꯃꯤꯇꯩꯂꯣꯟ", brx: "बर'", ne: "नेपाली", kok: "कोंकणी", mai: "मैथिली", doi: "डोगरी", ks: "کٲشُر", sd: "سنڌي", sa: "संस्कृतम्", sat: "ᱥᱟᱱᱛᱟᱲᱤ",
};

interface Match {
  slug: string;
  name: string;
  summary: string;
  status: Status;
  needs: string; // conditions we cannot check
  for_product: boolean; // suggested because one of the owner's tariff lines is linked to it
}
interface Product {
  name: string;
  kind: "own" | "related";
  lines: { code: string; description: string; group: string; schemes: { slug: string; rate: string }[]; deals?: Gain[] }[];
}
interface Local {
  understood: string;
  question: string;
  summaries: Record<string, string>;
  needs?: Record<string, string>;
  texts?: Record<string, string>;
}
interface Result {
  is_business: boolean;
  language: string;
  can_speak: boolean;
  english: string;
  understood: string;
  question: string;
  journey: "explore" | "grow";
  sells?: "goods" | "services" | "both" | "unknown";
  products_unchecked?: boolean;
  /** what a trade deal does to the duty abroad on the owner's own products; only products that gain */
  deals?: Gain[];
  schemes: Match[];
  products?: Product[];
  local?: Local;
}
interface Gain {
  deal: string;
  product: string;
  hs6: string[];
  duty_min: number;
  duty_max: number;
  lines: number;
  day_one: number;
  free_year: number;
  other: number;
  from_india: number;
  from_all: number;
}
export interface GainText {
  cardTitle: string;
  cardDuty: string;
  cardWhen: { dayOne: string; byYear: string };
  cardSome: string;
  cardNotYet: string;
  cardCta: string;
  lineDuty: string;
  buys: string;
  buysNone: string;
  million: string;
  billion: string;
  under: string;
}
// One exchange: what the owner said, and our answer once it arrives.
interface Turn {
  id: number;
  said: string;
  voice: boolean;
  res?: Result;
}

export interface SearchText {
  label: string;
  hint: string;
  replyHint: string;
  send: string;
  speak: string;
  stop: string;
  listening: string;
  writing: string;
  thinking: string;
  micBlocked: string;
  notHeard: string;
  failed: string;
  tooShort: string;
  conversation: string;
  you: string;
  spokeIn: string;
  answersIn: string;
  listen: string;
  stopListening: string;
  startAgain: string;
  productsTitle: string;
  relatedTitle: string;
  productsNote: string;
  relatedNote: string;
  productsLink: string;
  hsCode: string;
  under: string;
  refund: Record<string, string>;
  covered: Record<string, string>;
  chooseTitle: string;
  chooseNote: string;
  noneOfThese: string;
  noneChosen: string;
  changeChoice: string;
  appliesIf: string;
  servicesNote: string;
  productsUnchecked?: string;
  dealsLink?: string;
  matchesTitle: string;
  noMatches: string;
  allSchemes: string;
  nextTitle: string;
  next: { explore: string; grow: string };
  nextCta: string;
  status: Record<Status, string>;
}

type Phase = "idle" | "recording" | "transcribing" | "sending";
type Pref = "en" | "local";

const code = (language: string) => language.split("-")[0];

// site: the languages the whole website is available in.
export default function BusinessSearch({ lang, t, site, iec, locale, gains }: { lang: string; t: SearchText; site: string[]; iec: IecText; locale: string; gains: GainText }) {
  const [text, setText] = useState("");
  const [turns, setTurns] = useState<Turn[]>([]);
  const [pref, setPref] = useState<Pref | null>(null); // the reading language the visitor picked, if any
  const [phase, setPhase] = useState<Phase>("idle");
  const [seconds, setSeconds] = useState(0);
  const [problem, setProblem] = useState("");
  const [prompt, setPrompt] = useState(0);
  const [focused, setFocused] = useState(false);
  const [playing, setPlaying] = useState<number | "loading" | null>(null);
  // The tariff line the owner said is theirs, per product, when several could apply. "" = none of them.
  const [chosen, setChosen] = useState<Record<string, string>>({});

  const box = useRef<HTMLTextAreaElement>(null);
  const log = useRef<HTMLDivElement>(null);
  const rec = useRef<MediaRecorder | null>(null);
  // How long a pause ends a recording. An administrator can change it; these are used until the answer arrives.
  const times = useRef<VoiceTimes>(defaultTimes);
  useEffect(() => {
    fetch(apiBase() + "/v1/settings")
      .then((r) => (r.ok ? r.json() : null))
      .then((v) => {
        if (v && Number.isFinite(v.voice_silence_ms) && Number.isFinite(v.voice_no_speech_ms)) {
          times.current = { voice_silence_ms: v.voice_silence_ms, voice_no_speech_ms: v.voice_no_speech_ms };
        }
      })
      .catch(() => {});
  }, []);
  const audio = useRef<HTMLAudioElement | null>(null);
  const clips = useRef(new Map<string, string>());
  const fetching = useRef(new Map<number, Promise<Local>>());
  const started = useRef(false);
  const voiceFailed = useRef(false);
  const turnsRef = useRef(turns);
  turnsRef.current = turns;
  const prefRef = useRef(pref);
  prefRef.current = pref;

  const answered = turns.filter((x) => x.res);
  const latest = answered[answered.length - 1];
  // The owner's language is the latest one they used that is not English.
  const own = [...answered].reverse().find((x) => code(x.res!.language) !== "en")?.res!.language;
  const ownCode = own ? code(own) : "";
  const usedVoice = turns.some((x) => x.voice);
  // Someone who speaks may still prefer to read English, so spoken answers start in English and ask.
  // On a page that is already in their language there is nothing to ask.
  const reading: Pref = pref ?? (usedVoice && lang !== ownCode ? "en" : "local");
  const showLocal = reading === "local" && !!own;

  // Bring back the conversation when the visitor returns to this page in the same tab.
  useEffect(() => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(SAVED) || "null");
      if (Array.isArray(saved?.turns)) {
        setTurns(saved.turns);
        setPref(saved.pref ?? null);
        setChosen(saved.chosen ?? {});
      }
    } catch {}
  }, []);
  useEffect(() => {
    try {
      const done = turns.filter((x) => x.res);
      if (done.length) sessionStorage.setItem(SAVED, JSON.stringify({ turns: done, pref, chosen }));
      else if (phase === "idle") sessionStorage.removeItem(SAVED);
    } catch {}
  }, [turns, pref, phase, chosen]);

  // Cycle the question through the languages while the box is empty and nothing has been said.
  const cycling = text === "" && phase === "idle" && turns.length === 0;
  useEffect(() => {
    if (!cycling) return;
    const id = setInterval(() => setPrompt((p) => (p + 1) % PROMPTS.length), 2600);
    return () => clearInterval(id);
  }, [cycling]);

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight, 220) + "px";
  }, [text, turns.length]);

  useEffect(() => {
    if (phase !== "recording") return;
    const id = setInterval(() => setSeconds((s) => s + 1), 1000);
    return () => clearInterval(id);
  }, [phase]);
  useEffect(() => {
    if (phase === "recording" && seconds >= MAX_SECONDS) rec.current?.stop();
  }, [phase, seconds]);

  // Keep the newest message in view; older ones stay reachable by scrolling up.
  useEffect(() => {
    const el = log.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [turns, showLocal]);

  // When the visitor chooses their own language, fetch the wording for answers that only have English.
  useEffect(() => {
    if (!showLocal) return;
    for (const turn of turns) {
      const r = turn.res;
      if (!r || r.local || code(r.language) === "en") continue;
      localise(turn.id, r).catch(() => {});
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [showLocal, turns]);

  function localise(id: number, r: Result): Promise<Local> {
    let p = fetching.current.get(id);
    if (!p) {
      p = fetch(apiBase() + "/v1/intake/translate", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          language: r.language,
          understood: r.understood,
          question: r.question,
          slugs: r.schemes.map((s) => s.slug),
          texts: (r.products || []).flatMap((pr) => [pr.name, ...pr.lines.flatMap((l) => [l.description, l.group])]).filter(Boolean).slice(0, 80),
        }),
      }).then(async (res) => {
        if (!res.ok) throw new Error();
        const local: Local = await res.json();
        setTurns((all) => all.map((x) => (x.id === id && x.res ? { ...x, res: { ...x.res, local } } : x)));
        return local;
      });
      p.catch(() => fetching.current.delete(id));
      fetching.current.set(id, p);
    }
    return p;
  }

  function begin() {
    if (!started.current) {
      started.current = true;
      track("intake_started");
    }
  }

  function typed(value: string) {
    begin();
    if (voiceFailed.current) {
      voiceFailed.current = false;
      track("switched_to_typing");
    }
    setProblem("");
    setText(value.slice(0, MAX_CHARS));
  }

  function voiceProblem(message: string) {
    voiceFailed.current = true;
    track("voice_failed");
    setProblem(message);
    setPhase("idle");
    box.current?.focus();
  }

  async function startRecording() {
    setProblem("");
    stopAudio();
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
      return voiceProblem(t.micBlocked);
    }
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch {
      return voiceProblem(t.micBlocked);
    }
    begin();
    track("voice_started");
    const type = ["audio/webm;codecs=opus", "audio/webm", "audio/mp4", "audio/ogg"].find((m) => MediaRecorder.isTypeSupported(m));
    const r = new MediaRecorder(stream, type ? { mimeType: type } : undefined);
    const parts: Blob[] = [];
    const stop = () => r.state === "recording" && r.stop();
    // stops by itself when the speaker has finished, or when nobody speaks at all
    const ears = watchVoice(stream, times.current, { finished: stop, nobodySpoke: stop });
    r.ondataavailable = (e) => e.data.size && parts.push(e.data);
    r.onstop = async () => {
      stream.getTracks().forEach((tr) => tr.stop());
      const spoke = ears.spoke();
      void ears.cue("end");
      ears.close();
      if (ears.working && !spoke) {
        // nobody spoke: nothing is sent to the speech service
        track("voice_no_speech");
        return voiceProblem(t.notHeard);
      }
      setPhase("transcribing");
      let heard: { text: string; language: string };
      try {
        const clip = new Blob(parts, { type: r.mimeType || "audio/webm" });
        const res = await fetch(apiBase() + "/v1/intake/voice", {
          method: "POST",
          headers: { "Content-Type": (clip.type || "audio/webm").split(";")[0] },
          body: clip,
        });
        if (!res.ok) throw new Error();
        heard = await res.json();
      } catch {
        return voiceProblem(t.failed);
      }
      if (!heard.text || heard.text.trim().length < 2) return voiceProblem(t.notHeard);
      // A spoken turn is sent straight away; the words heard are shown in the conversation.
      send(heard.text, heard.language || "");
    };
    rec.current = r;
    setSeconds(0);
    setPhase("recording");
    await ears.cue("start"); // the tone ends before recording begins, so it is not in the clip
    r.start();
    ears.begin();
  }

  // Sends one message. spokenIn is the language the speech service heard, for a spoken turn.
  async function send(message: string, spokenIn?: string) {
    const value = message.trim();
    const voice = spokenIn !== undefined;
    const before = turnsRef.current.filter((x) => x.res);
    // The first message has to describe something; a later answer can be as short as "no".
    if (value.length < (before.length ? 2 : 3)) {
      setProblem(t.tooShort);
      setPhase("idle");
      return;
    }
    setProblem("");
    setPhase("sending");
    const id = Date.now();
    setTurns([...before, { id, said: value, voice }]);
    if (!voice) setText("");
    // Earlier turns go back with each message; the server keeps nothing.
    const history = before.slice(-6).map((x, i, list) => ({ asked: i > 0 ? list[i - 1].res!.question : "", said: x.res!.english }));
    const ownLanguage = [...before].reverse().find((x) => code(x.res!.language) !== "en")?.res!.language || "";
    const readsEnglish = (prefRef.current ?? (voice || before.some((x) => x.voice) ? "en" : "local")) === "en";
    try {
      const res = await fetch(apiBase() + "/v1/intake", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text: value, language: spokenIn || "", reply: readsEnglish ? "en" : "", owner_language: ownLanguage, asked: before.length ? before[before.length - 1].res!.question : "", history }),
      });
      if (!res.ok) throw new Error();
      const r: Result = await res.json();
      setTurns((all) => all.map((x) => (x.id === id ? { ...x, res: r } : x)));
      track("results_viewed");
    } catch {
      setTurns((all) => all.filter((x) => x.id !== id));
      if (!voice) setText(value);
      setProblem(t.failed);
    }
    setPhase("idle");
  }

  function stopAudio() {
    audio.current?.pause();
    setPlaying(null);
  }

  // Reads an answer aloud in the owner's language. The sound is fetched only when asked for.
  async function listen(turn: Turn) {
    if (playing === turn.id) return stopAudio();
    stopAudio();
    const r = turn.res!;
    setPlaying("loading");
    try {
      let words = [r.understood, r.question];
      if (code(r.language) !== "en") {
        const local = r.local ?? (await localise(turn.id, r));
        words = [local.understood, local.question];
      }
      const key = turn.id + r.language;
      let url = clips.current.get(key);
      if (!url) {
        const res = await fetch(apiBase() + "/v1/intake/speak", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ language: r.language, text: words.filter(Boolean).join(" ") }),
        });
        if (!res.ok) throw new Error();
        url = URL.createObjectURL(await res.blob());
        clips.current.set(key, url);
      }
      const a = (audio.current ??= new Audio());
      a.src = url;
      a.onended = () => setPlaying(null);
      await a.play();
      setPlaying(turn.id);
    } catch {
      setPlaying(null);
      setProblem(t.failed);
    }
  }

  function startAgain() {
    stopAudio();
    setTurns([]);
    setPref(null);
    setChosen({});
    setText("");
    setProblem("");
    box.current?.focus();
  }

  const busy = phase === "transcribing" || phase === "sending";
  const p = PROMPTS[prompt];
  const wording = (r: Result) => (showLocal && r.local && code(r.language) !== "en" ? r.local : null);
  const latestLocal = latest ? wording(latest.res!) : null;
  // Product names and tariff wording in the reader's language, when we have them.
  const tx = (english: string) => latestLocal?.texts?.[english.replace(/\s+/g, " ").trim()] || english;
  // A tariff line's legal wording is English. A translation can blur a word the code depends on
  // (knitted or woven), so the official wording stays visible beneath it.
  const official = (english: string) =>
    tx(english) !== english && (
      <span lang="en" className="block text-sm font-normal text-muted">
        {english}
      </span>
    );
  // Choosing a reading language changes the whole site, not only the answers: go to that
  // language's pages, taking the conversation along.
  function choose(choice: Pref) {
    setPref(choice);
    const target = choice === "en" ? "en" : site.includes(ownCode) ? ownCode : lang;
    if (target === lang) return;
    try {
      sessionStorage.setItem(SAVED, JSON.stringify({ turns: turns.filter((x) => x.res), pref: choice, chosen }));
      localStorage.setItem(KEYS.lang, target);
    } catch {}
    window.location.assign(base(`/${target}/`));
  }
  // A choice is remembered by product name, so it carries over when a later turn finds the same lines.
  const key = (name: string) => name.trim().toLowerCase().replace(/s$/, "");
  const shown = (pr: Product) => {
    const pick = chosen[key(pr.name)];
    if (pr.kind !== "own" || pr.lines.length < 2 || pick === undefined) return pr.lines;
    return pr.lines.filter((l) => l.code === pick);
  };
  const mustChoose = (pr: Product) => pr.kind === "own" && pr.lines.length > 1 && !(key(pr.name) in chosen);
  // A scheme suggested because of a product link is dropped if the lines the owner settled on do not carry it.
  const ownLines = (latest?.res?.products || []).filter((pr) => pr.kind === "own").flatMap(shown);
  const schemesShown = (latest?.res?.schemes || []).filter(
    (sc) => !sc.for_product || ownLines.length === 0 || ownLines.some((l) => l.schemes.some((x) => x.slug === sc.slug)),
  );

  return (
    <div>
      {turns.length > 0 && (
        <div className="mb-3">
          {own && (
            <div className="mb-3 flex flex-wrap items-center gap-2 rounded-2xl bg-soft px-4 py-3" data-reading-choice>
              <span className="mr-1">{usedVoice && pref === null ? t.spokeIn.replace("{language}", OWN_NAME[ownCode] || ownCode) : t.answersIn}</span>
              {(["local", "en"] as Pref[]).map((choice) => (
                <button
                  key={choice}
                  type="button"
                  aria-pressed={pref !== null && reading === choice}
                  lang={choice === "local" ? ownCode : "en"}
                  onClick={() => choose(choice)}
                  className={`min-h-11 rounded-full border px-4 font-semibold ${pref !== null && reading === choice ? "border-accent bg-accent text-accent-ink" : "border-line bg-surface text-ink"}`}
                >
                  {choice === "local" ? OWN_NAME[ownCode] || ownCode : "English"}
                </button>
              ))}
            </div>
          )}

          <div
            ref={log}
            role="log"
            aria-label={t.conversation}
            tabIndex={0}
            className="max-h-[21rem] space-y-4 overflow-y-auto overscroll-contain rounded-2xl border border-line bg-surface p-4"
          >
            {turns.map((turn) => {
              const r = turn.res;
              const local = r ? wording(r) : null;
              return (
                <div key={turn.id} className="space-y-3" data-turn>
                  <div className="flex justify-end">
                    <p dir="auto" className="max-w-[85%] rounded-2xl rounded-br-md bg-soft px-4 py-2.5">
                      <span className="sr-only">{t.you}: </span>
                      {turn.said}
                    </p>
                  </div>
                  {!r ? (
                    <p role="status" className="flex items-center gap-2 text-muted">
                      <span aria-hidden="true" className="size-4 animate-spin rounded-full border-2 border-current border-t-transparent" />
                      {t.thinking}
                    </p>
                  ) : (
                    <div lang={local ? code(r.language) : "en"} dir="auto" data-answer>
                      <p className="text-lg">{local ? local.understood : r.understood}</p>
                      {r.question && <p className="mt-2 text-lg font-semibold">{local ? local.question : r.question}</p>}
                      {r.can_speak && (
                        <button
                          type="button"
                          lang="en"
                          disabled={playing === "loading"}
                          onClick={() => listen(turn)}
                          className="mt-1 inline-flex min-h-11 items-center gap-2 font-semibold text-accent disabled:opacity-50"
                        >
                          <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                            {playing === turn.id ? <rect x="6" y="6" width="12" height="12" rx="2" fill="currentColor" /> : <path d="M4 9v6h4l5 4V5L8 9H4zM16.5 8.5a5 5 0 0 1 0 7M19 6a8.5 8.5 0 0 1 0 12" />}
                          </svg>
                          {playing === turn.id
                            ? t.stopListening
                            : t.listen.replace("{language}", code(r.language) === "en" ? "English" : OWN_NAME[code(r.language)] || "")}
                        </button>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      )}

      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (phase === "idle") send(text);
        }}
        onClick={() => box.current?.focus()}
        className={`cursor-text rounded-3xl border bg-surface p-3 shadow-[0_2px_16px_rgb(0_0_0/0.07)] transition-colors ${focused ? "border-accent" : "border-line"}`}
      >
        <div className="relative">
          <textarea
            ref={box}
            value={text}
            rows={turns.length ? 1 : 2}
            aria-label={latest?.res?.question || t.label}
            maxLength={MAX_CHARS}
            readOnly={phase !== "idle"}
            onFocus={() => setFocused(true)}
            onBlur={() => setFocused(false)}
            onChange={(e) => typed(e.target.value)}
            onKeyDown={(e) => {
              // Enter sends, Shift+Enter makes a new line. Never while a keyboard is still composing a letter.
              if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                if (phase === "idle") send(text);
              }
            }}
            className="block w-full resize-none bg-transparent px-2 pt-1.5 text-lg leading-7 text-ink"
            style={{ outline: "none" }}
          />
          {text === "" && phase !== "recording" && phase !== "transcribing" && (
            <div aria-hidden="true" className="pointer-events-none absolute inset-x-2 top-1.5 overflow-hidden text-lg leading-7 text-muted">
              {turns.length ? (
                <span className="block truncate">{t.replyHint}</span>
              ) : (
                <span key={prompt} lang={p.lang} dir={p.rtl ? "rtl" : "ltr"} className="prompt-in block">
                  {p.text}
                </span>
              )}
            </div>
          )}
          {text === "" && (phase === "recording" || phase === "transcribing") && (
            <div className="pointer-events-none absolute inset-x-2 top-1.5 flex items-center gap-2.5 text-lg leading-7 text-ink" role="status">
              {phase === "recording" ? (
                <>
                  <span aria-hidden="true" className="size-3 shrink-0 animate-pulse rounded-full bg-warn" />
                  <span>{t.listening}</span>
                  <span className="tabular-nums text-muted">
                    0:{String(seconds).padStart(2, "0")} / 0:{MAX_SECONDS}
                  </span>
                </>
              ) : (
                <span className="text-muted">{t.writing}</span>
              )}
            </div>
          )}
        </div>

        <div className="mt-2 flex items-center gap-2">
          <p className="min-w-0 flex-1 px-2 text-sm text-muted">{t.hint}</p>
          {phase === "recording" ? (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                rec.current?.stop();
              }}
              aria-label={t.stop}
              className="flex size-12 shrink-0 items-center justify-center rounded-full bg-warn text-surface"
            >
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5" fill="currentColor">
                <rect x="6" y="6" width="12" height="12" rx="2" />
              </svg>
            </button>
          ) : (
            <button
              type="button"
              disabled={busy}
              onClick={(e) => {
                e.stopPropagation();
                startRecording();
              }}
              aria-label={t.speak}
              className="flex size-12 shrink-0 items-center justify-center rounded-full text-ink hover:bg-soft disabled:opacity-40"
            >
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <rect x="9" y="3" width="6" height="11" rx="3" />
                <path d="M5 11a7 7 0 0 0 14 0M12 18v3" />
              </svg>
            </button>
          )}
          <button
            type="submit"
            disabled={phase !== "idle" || text.trim() === ""}
            aria-label={t.send}
            data-cta="home_search"
            className="flex size-12 shrink-0 items-center justify-center rounded-full bg-accent text-accent-ink disabled:opacity-40"
          >
            {busy ? (
              <span aria-hidden="true" className="size-5 animate-spin rounded-full border-2 border-current border-t-transparent" />
            ) : (
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                <path d="M12 19V5M6 11l6-6 6 6" />
              </svg>
            )}
          </button>
        </div>
      </form>

      <p role="alert" className={problem ? "mt-3 rounded-xl bg-warn-bg px-4 py-3 text-warn" : "sr-only"}>
        {problem}
      </p>

      {turns.length > 0 && (
        <button type="button" onClick={startAgain} className="mt-2 min-h-11 font-semibold text-accent underline underline-offset-4">
          {t.startAgain}
        </button>
      )}

      {latest?.res?.is_business && (
        <section className="mt-6" aria-live="polite">
          <div className="mb-8 rounded-2xl bg-soft p-5" data-next>
            <h2 className="text-xl font-bold">{t.nextTitle}</h2>
            <p className="mt-2 text-muted">{t.next[latest.res.journey]}</p>
            <Link
              href={`/${lang}/start/${latest.res.journey}/`}
              data-cta="home_next_steps"
              className="mt-4 inline-flex min-h-12 items-center justify-center gap-2 rounded-2xl bg-accent px-5 py-2.5 font-semibold text-accent-ink"
            >
              {t.nextCta}
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                <path d="M5 12h14M13 6l6 6-6 6" />
              </svg>
            </Link>
            {t.dealsLink && latest.res.sells !== "services" && (
              <Link href={`/${lang}/deals/`} data-cta="search_deals" className="mt-3 flex min-h-11 items-center font-semibold text-accent underline underline-offset-4">
                {t.dealsLink}
              </Link>
            )}
          </div>
          {/* a business whose own product gains from a trade deal hears it in the first answer */}
          {(latest.res.deals || []).map((g) => (
            <div key={g.deal + g.product} className="mb-8 rounded-2xl border-2 border-accent bg-surface p-5" data-gain={g.deal}>
              <h2 className="text-xl font-bold">{gains.cardTitle.replace("{product}", latest.res!.local?.texts?.[g.product] || g.product)}</h2>
              <p className="mt-2 text-lg">
                {gains.cardDuty.replace("{duty}", dutyRange(g.duty_min, g.duty_max, locale))}{" "}
                <strong className="font-bold text-ok">{g.day_one === g.lines ? gains.cardWhen.dayOne : gains.cardWhen.byYear.replace("{n}", String(g.free_year))}</strong>
              </p>
              {g.from_all > 0 && (
                <p className="mt-2 text-muted">
                  {(g.from_india >= 1e6 ? gains.buys : gains.buysNone).replace("{all}", euros(g.from_all, locale, gains)).replace("{india}", euros(g.from_india, locale, gains))}
                </p>
              )}
              {g.other > 0 && <p className="mt-2 text-muted">{gains.cardSome}</p>}
              <p className="mt-2 text-muted">{gains.cardNotYet}</p>
              <Link
                href={`/${lang}/deals/${g.deal}/gains/?q=${g.hs6[0]}`}
                data-cta="search_gain"
                className="mt-4 inline-flex min-h-12 items-center justify-center gap-2 rounded-2xl bg-accent px-5 py-2.5 font-semibold text-accent-ink"
              >
                {gains.cardCta}
                <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M5 12h14M13 6l6 6-6 6" />
                </svg>
              </Link>
            </div>
          ))}
          {/* what the owner said tells us whether they export already; an exporter is asked to confirm the IEC */}
          <div className="mb-8 empty:hidden">
            <IecCheck lang={lang} locale={locale} t={iec} place="prompt" says={latest.res.journey === "grow" ? "yes" : "no"} />
          </div>
          {(["own", "related"] as const).map((kind) => {
            const group = (latest.res!.products || []).filter((pr) => pr.kind === kind);
            if (!group.length) return null;
            return (
              <div key={kind} className="mb-8" data-products={kind}>
                <h2 className="text-2xl font-bold">{kind === "own" ? t.productsTitle : t.relatedTitle}</h2>
                <p className="mt-2 text-muted">{kind === "own" ? t.productsNote : t.relatedNote}</p>
                <ul className="mt-4 space-y-3">
                  {group.flatMap((pr) =>
                    mustChoose(pr)
                      ? [
                          <li key={"choose-" + pr.name} className="rounded-2xl border-2 border-accent bg-surface p-4" data-choose>
                            <p className="text-lg font-semibold">{t.chooseTitle.replace("{product}", tx(pr.name))}</p>
                            <p className="mt-1 text-sm text-muted">{t.chooseNote}</p>
                            <div className="mt-3 space-y-2">
                              {pr.lines.map((l) => (
                                <button
                                  key={l.code}
                                  type="button"
                                  onClick={() => {
                                    track("hs_code_changed");
                                    setChosen((c) => ({ ...c, [key(pr.name)]: l.code }));
                                  }}
                                  className="block min-h-12 w-full rounded-xl border border-line bg-bg px-4 py-3 text-left hover:border-accent"
                                >
                                  <span className="block font-semibold">{tx(l.description)}</span>
                                  {official(l.description)}
                                  {l.group && <span className="block text-sm text-muted">{tx(l.group)}</span>}
                                </button>
                              ))}
                              <button
                                type="button"
                                onClick={() => setChosen((c) => ({ ...c, [key(pr.name)]: "" }))}
                                className="min-h-11 px-1 font-semibold text-accent underline underline-offset-4"
                              >
                                {t.noneOfThese}
                              </button>
                            </div>
                          </li>,
                        ]
                      : chosen[key(pr.name)] === "" && pr.kind === "own" && pr.lines.length > 1
                        ? [
                            <li key={"none-" + pr.name} className="rounded-2xl border border-line bg-surface p-4" data-none>
                              <p>{t.noneChosen.replace("{product}", tx(pr.name))}</p>
                              <button
                                type="button"
                                onClick={() => setChosen(({ [key(pr.name)]: _, ...rest }) => rest)}
                                className="mt-1 min-h-11 font-semibold text-accent underline underline-offset-4"
                              >
                                {t.changeChoice}
                              </button>
                            </li>,
                          ]
                      : shown(pr).map((l) => (
                      <li key={l.code} className="rounded-2xl border border-line bg-surface p-4">
                        <p className="font-semibold">{tx(l.description)}</p>
                        {official(l.description)}
                        {l.group && l.group.toLowerCase() !== l.description.toLowerCase() && (
                          <p className="mt-0.5 text-sm text-muted">
                            {t.under} {tx(l.group)}
                          </p>
                        )}
                        <p className="mt-2 text-muted">
                          {t.hsCode} <span className="font-semibold tabular-nums text-ink">{l.code}</span>
                        </p>
                        {l.schemes.map((sc) => (
                          <Link
                            key={sc.slug}
                            href={`/${lang}/schemes/${sc.slug}/`}
                            onClick={() => track("scheme_opened", { slug: sc.slug })}
                            className="mt-1 flex min-h-11 flex-wrap items-center gap-x-2 text-accent underline underline-offset-4"
                          >
                            {sc.rate ? (
                              <>
                                <span>{t.refund[sc.slug] || sc.slug}</span>
                                <span className="font-semibold">{sc.rate}</span>
                              </>
                            ) : (
                              <span>{t.covered[sc.slug] || sc.slug}</span>
                            )}
                          </Link>
                        ))}
                        {(l.deals || []).map((g) => (
                          <Link
                            key={g.deal}
                            href={`/${lang}/deals/${g.deal}/gains/?q=${l.code.slice(0, 6)}`}
                            data-cta="line_gain"
                            className="mt-1 flex min-h-11 flex-wrap items-center gap-x-2 text-accent underline underline-offset-4"
                          >
                            <span>{gains.lineDuty.replace("{duty}", dutyRange(g.duty_min, g.duty_max, locale))}</span>
                            <span className="font-semibold">{g.day_one === g.lines ? gains.cardWhen.dayOne : gains.cardWhen.byYear.replace("{n}", String(g.free_year))}</span>
                          </Link>
                        ))}
                        {pr.kind === "own" && pr.lines.length > 1 && (
                          <button
                            type="button"
                            onClick={() => setChosen(({ [key(pr.name)]: _, ...rest }) => rest)}
                            className="mt-1 min-h-11 font-semibold text-accent underline underline-offset-4"
                          >
                            {t.changeChoice}
                          </button>
                        )}
                      </li>
                    )),
                  )}
                </ul>
              </div>
            );
          })}
          {!!latest.res.products?.length && (
            <Link href={`/${lang}/schemes/rodtep/list/`} className="-mt-5 mb-8 inline-flex min-h-11 items-center font-semibold text-accent underline underline-offset-4">
              {t.productsLink}
            </Link>
          )}
          <h2 className="text-2xl font-bold">{t.matchesTitle}</h2>
          {latest.res.sells === "services" && <p className="mt-2 text-muted">{t.servicesNote}</p>}
          {latest.res.products_unchecked && t.productsUnchecked && (
            <p className="mt-2 rounded border-l-4 border-amber-500 bg-amber-50 px-3 py-2">{t.productsUnchecked}</p>
          )}
          {schemesShown.length === 0 ? (
            <p className="mt-3 text-muted">{t.noMatches}</p>
          ) : (
            <ul className="mt-4 space-y-3">
              {schemesShown.map((s) => (
                <li key={s.slug}>
                  <Link
                    href={`/${lang}/schemes/${s.slug}/`}
                    onClick={() => track("scheme_opened", { slug: s.slug })}
                    className="block rounded-2xl border border-line bg-surface p-4 hover:border-accent"
                  >
                    <StatusBadge status={s.status} label={t.status[s.status]} />
                    <h3 className="mt-2 text-lg font-semibold">{s.name}</h3>
                    <p lang={latestLocal ? code(latest.res!.language) : "en"} dir="auto" className="mt-1 text-muted">
                      {latestLocal?.summaries[s.slug] || s.summary}
                    </p>
                    {s.needs && (
                      <p lang={latestLocal?.needs?.[s.slug] ? code(latest.res!.language) : "en"} dir="auto" className="mt-2 text-sm">
                        <span className="font-semibold">{t.appliesIf}</span> {latestLocal?.needs?.[s.slug] || s.needs}
                      </p>
                    )}
                  </Link>
                </li>
              ))}
            </ul>
          )}
          <Link href={`/${lang}/schemes/`} className="mt-4 inline-flex min-h-11 items-center font-semibold text-accent underline underline-offset-4">
            {t.allSchemes}
          </Link>

        </section>
      )}
    </div>
  );
}
