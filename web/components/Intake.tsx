"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import ProductPicker, { type PickerText } from "@/components/ProductPicker";
import StatePicker from "@/components/StatePicker";
import type { Dictionary } from "@/dictionaries/en";
import { answering, asks, hasSubject, progress, spentScope, type At } from "@/lib/flow";
import { plainLabel } from "@/lib/plainLabel";
import { track } from "@/lib/track";
import { useFlow } from "@/lib/useFlow";

const chip = "inline-flex min-h-12 items-center gap-2 rounded-full border-[1.5px] px-[1.125rem] font-semibold transition-transform duration-75 active:translate-y-0.5";
const chipOff = "border-edge bg-surface text-ink shadow-[0_2px_0_var(--line)] hover:border-accent";
// chosen is the indigo tint, never marigold: choosing an answer is not the screen's main action
const chipOn = "border-accent bg-tint text-tint-ink ring-1 ring-inset ring-accent";
const quiet = "min-h-11 min-w-11 font-semibold text-accent underline underline-offset-4";
const solid = "btn";
const micIcon = (
  <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
    <rect x="9" y="3" width="6" height="11" rx="3" />
    <path d="M5 11a7 7 0 0 0 14 0M12 18v3" />
  </svg>
);

/** The states that draw the questions when there is something to ask about. */
const OVER_QUESTIONS: readonly At[] = ["asking", "listening", "transcribing", "unheard", "mic_off"];

export interface IntakeVoiceText extends Omit<PickerText, keyof Dictionary["intake"] | "cancel"> {
  micBlocked: string;
  notHeard: string;
}

// The home page's one conversation: what do you make, where from, do you export. Then the plan.
// Every rule about what comes next lives in lib/flow.ts; this only draws `flow.at` and sends events.
// A fact that is already known is shown, never asked: the screen is "what we understood" and the one
// open question (docs/FLOW.md 2.10). If the person started with the microphone, that question is
// also listened for, with the choices to tap always on screen.
export default function Intake({
  lang,
  t,
  voice,
  stage,
  src,
  sayLang,
}: {
  lang: string;
  t: Dictionary["intake"];
  voice: IntakeVoiceText;
  stage: Dictionary["plan"]["stage"];
  src: string;
  /** the language the questions are written in ("en" until this language's wording is translated) */
  sayLang: string;
}) {
  const { flow, was, send, mic } = useFlow("home", lang);
  const { at, ctx } = flow;
  const { draft } = ctx;
  // On the way to the plan the screen the person was on is held still (docs/FLOW.md 2.13).
  const held = at === "to_plan";
  const base = held ? was : flow;
  const onQuestions = OVER_QUESTIONS.includes(base.at) && answering(base.ctx.draft);
  const ask = asks(base.ctx);
  // An allowance for voice and sentence search is used up (the API's 402). Said where the person is looking;
  // typing a product name and every tap still work, and nothing is asked again behind their back.
  const spent = spentScope(ctx.problem);

  const box = useRef<HTMLTextAreaElement>(null);
  const head = useRef<HTMLHeadingElement>(null);
  const understood = useRef<HTMLHeadingElement>(null);
  const log = useRef<HTMLDivElement>(null);
  const wrap = useRef<HTMLDivElement>(null);
  const shown = useRef("box");
  const wasAt = useRef(at);
  const started = useRef(false);

  const begin = () => {
    if (started.current) return;
    started.current = true;
    track("intake_started");
  };

  // Focus follows the flow: to the question when it appears or changes, to what we understood when
  // nothing is open, and back to the box when the person is sent back to it.
  const view = onQuestions ? ask : "box";
  useEffect(() => {
    const from = shown.current;
    const fromAt = wasAt.current;
    shown.current = view;
    wasAt.current = at;
    if (held || at === "boot") return;
    if (view !== "box") {
      if (view === from) return;
      // From the box to the questions is a new screen on a phone: it starts at the top, so the question
      // and its choices are in view. Not on arriving from another page, which already starts at the top.
      if (from === "box" && fromAt !== "boot") wrap.current?.scrollIntoView({ block: "start" });
      // The state box may have been scrolled to the top for the keyboard: the next question starts with
      // what we understood in view again.
      else if (wrap.current && wrap.current.getBoundingClientRect().top < 0) wrap.current.scrollIntoView({ block: "start" });
      (view === "confirm" ? understood : head).current?.focus({ preventScroll: true });
    } else if ((at === "start" && (fromAt === "sending" || from !== "box")) || (at === "mic_off" && fromAt !== "mic_off")) {
      box.current?.focus();
    }
  }, [view, at, held]);

  // The newest thing heard is kept in view.
  const turns = ctx.turns.length;
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight;
  }, [turns, onQuestions]);

  // "Listen to the question" uses the browser's own voice: no request and no cost. Only when it has one for this wording.
  const [canSay, setCanSay] = useState(false);
  useEffect(() => {
    if (typeof speechSynthesis === "undefined") return;
    const check = () => setCanSay(speechSynthesis.getVoices().some((v) => v.lang.toLowerCase().startsWith(sayLang)));
    check();
    speechSynthesis.addEventListener?.("voiceschanged", check);
    return () => {
      speechSynthesis.removeEventListener?.("voiceschanged", check);
      speechSynthesis.cancel();
    };
  }, [sayLang]);
  // The other way round: when the microphone opens, the page stops speaking. Its own question has the word
  // "already" in it, and a microphone that heard that would take it for a yes.
  useEffect(() => {
    if (at !== "listening" || typeof speechSynthesis === "undefined") return;
    try {
      speechSynthesis.cancel();
    } catch {}
  }, [at]);
  const say = (words: string) => {
    send({ type: "CLOSE" }); // the microphone is closed first, so the page does not hear itself
    try {
      speechSynthesis.cancel();
      const u = new SpeechSynthesisUtterance(words);
      u.lang = sayLang === "en" ? "en-IN" : `${sayLang}-IN`;
      speechSynthesis.speak(u);
    } catch {}
  };


  if (onQuestions) {
    const pending = base.ctx.draft.pending[0];
    // What we understood is read from the screen being held, so the answer just given adds no row under
    // the person's finger on the way to the plan. The choice they tapped still shows as chosen (`draft`).
    const known = base.ctx.draft;
    const names = known.stage === "no_business" ? stage.no_business : [...known.products.map((p) => p.name || `${p.hs6.slice(0, 4)} ${p.hs6.slice(4)}`), ...known.pending.map((p) => p.name)].filter(Boolean).join(" · ");
    const stateName = known.state ? (t.states[known.state] ?? known.state) : t.stateNone;
    const exportsName = known.stage && known.stage !== "no_business" ? stage[known.stage] : "";
    const editing = base.ctx.editing;
    const spoken = ctx.voice && (ask === "state" || ask === "exports");
    const heard = ctx.turns[ctx.turns.length - 1]?.heard ?? "";
    const micMessage = spent
      ? `${t.spent[spent]} ${t.spent.answer}`
      : ctx.problem === "not_heard"
        ? t.voice.notHeardAnswer
        : ctx.problem === "not_matched"
          ? (ask === "state" ? t.voice.notMatchedState : t.voice.notMatchedYesNo).replace("{words}", heard)
          : ctx.problem === "voice_down"
            ? t.voice.downAnswer
            : ctx.problem === "mic_off"
              ? t.voice.micOffAnswer
              : "";

    const fact = (name: "product" | "state" | "exports", text: string, change: () => void) => (
      <li data-fact={name} className="flex items-center gap-3 py-1">
        <span className="min-w-0 flex-1 font-semibold">{text}</span>
        {editing !== name && (
          <button
            type="button"
            aria-label={t.changeOf.replace("{answer}", text)}
            onClick={() => {
              track("profile_field_corrected", { field: name });
              change();
            }}
            className={quiet}
          >
            {t.change}
          </button>
        )}
      </li>
    );
    const heading = (text: string) => (
      <h2 ref={head} tabIndex={-1} id={`q-${ask}`} className="text-xl font-bold">
        {text}
      </h2>
    );
    const keep = (answer: string) =>
      editing && (
        <button type="button" onClick={() => send({ type: "EDIT", question: null })} className={quiet} data-keep>
          {t.keep.replace("{answer}", answer)}
        </button>
      );

    // The microphone beside a question. It keeps one shape in every state, so the choices under it do not move.
    // On the way to the plan after a spoken answer it stays as it was, like the rest of the held screen.
    const micAt = held && base.at === "transcribing" ? "transcribing" : at;
    const voiceBlock = (question: string, hint: string) =>
      (spoken || micMessage) && (
        <div className="mt-3 rounded-2xl bg-soft p-3" data-voice={at}>
          <p role={micMessage ? "alert" : "status"} data-problem={ctx.problem ?? ""} className="min-h-16">
            {micAt === "listening" ? (
              <>
                <span className="flex items-center gap-2.5 font-semibold">
                  <span aria-hidden="true" className="size-3 shrink-0 animate-pulse rounded-full bg-warn" />
                  {voice.listening}
                  {/* not read out: a screen reader would say every second */}
                  <span aria-hidden="true" className="font-normal tabular-nums text-muted">
                    0:{String(mic.seconds).padStart(2, "0")} / 0:{String(mic.max).padStart(2, "0")}
                  </span>
                </span>
                <span className="block text-sm text-muted">{hint}</span>
              </>
            ) : micAt === "transcribing" ? (
              <>
                <span className="block text-muted">{voice.writing}</span>
                {/* the hint keeps its lines, unseen, so the choices under this block stay where they were */}
                <span aria-hidden="true" className="invisible block text-sm">
                  {hint}
                </span>
              </>
            ) : (
              micMessage || <span className="text-sm text-muted">{hint}</span>
            )}
          </p>
          <div className="mt-1 flex min-h-12 flex-wrap items-center gap-x-4 gap-y-1">
            {micAt === "listening" && (
              <button type="button" onClick={mic.stop} className={`${chip} ${chipOn}`}>
                {voice.stop}
              </button>
            )}
            {(micAt === "listening" || micAt === "transcribing") && (
              <button type="button" onClick={() => send({ type: "CLOSE" })} className={quiet}>
                {t.voice.cancel}
              </button>
            )}
            {spoken && (micAt === "asking" || micAt === "unheard" || micAt === "to_plan") && (
              <button type="button" onClick={() => send({ type: "MIC" })} className={`${chip} ${chipOff} gap-2`} data-mic-answer>
                {micIcon}
                {t.voice.answerByVoice}
              </button>
            )}
            {spoken && canSay && (at === "asking" || at === "unheard") && (
              <button type="button" onClick={() => say(question)} className={quiet} data-say>
                {t.voice.listenQ}
              </button>
            )}
          </div>
        </div>
      );

    let question: ReactNode = null;
    if (ask === "closest" && pending) {
      question = (
        <>
          {heading(t.closest.replace("{product}", pending.name || "product"))}
          <ul className="mt-3 space-y-2">
            {pending.choices.map((c, i) => (
              <li key={c.hs6}>
                <button type="button" onClick={() => send({ type: "CHOOSE", choice: i })} className="block min-h-14 w-full rounded-2xl border-[1.5px] border-edge bg-surface px-4 py-3 text-left shadow-[0_2px_0_var(--line)] hover:border-accent">
                  <span className="block font-semibold">{plainLabel(c.label, pending.choices.map((x) => x.label))}</span>
                  {c.under && c.under !== c.label && <span className="block text-sm text-muted">{c.under}</span>}
                </button>
              </li>
            ))}
          </ul>
          <button type="button" onClick={() => send({ type: "CHOOSE", choice: null })} className={`mt-2 ${quiet}`}>
            {t.noneOfThese}
          </button>
        </>
      );
    } else if (ask === "product") {
      question = (
        <>
          {heading(t.heading)}
          <ProductPicker
            t={{ ...t, ...voice, cancel: t.voice.cancel }}
            src={src}
            busy={false}
            off={false}
            mic="idle"
            seconds={0}
            max={0}
            said=""
            noMic
            boxRef={box}
            onStart={() => {}}
            onPick={(product) => send({ type: "PICK", product })}
            onSend={(text) => send({ type: "SEND", text })}
            onMic={() => {}}
            onStop={() => {}}
            onCancel={() => {}}
          />
          <div className="mt-3">{keep(names || (pending ? pending.name : ""))}</div>
        </>
      );
    } else if (ask === "state") {
      const q = known.stage === "no_business" ? t.stateQNoBusiness : t.stateQ;
      question = (
        <>
          {heading(q)}
          {voiceBlock(q, t.voice.sayState)}
          {/* the person chose to type: the microphone closes, so it does not time out or hear the keys while they do */}
          <div className="mt-3" onFocus={() => at === "listening" && send({ type: "CLOSE" })}>
            <StatePicker t={t} labelledBy="q-state" current={draft.state} onPick={(state) => send({ type: "SET_STATE", state })} />
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-x-5">
            <button type="button" onClick={() => send({ type: "SKIP_STATE" })} className={quiet} data-skip>
              {t.skip}
            </button>
            {known.stateAnswered && keep(stateName)}
          </div>
        </>
      );
    } else if (ask === "exports") {
      question = (
        <>
          {heading(t.exportsQ)}
          {voiceBlock(t.exportsQ, t.voice.sayYesNo)}
          <div className="mt-3 flex flex-wrap items-center gap-2">
            {([true, false] as const).map((yes) => {
              const on = draft.stage === (yes ? "exporting" : "not_exporting");
              return (
                <button key={String(yes)} type="button" aria-pressed={on} onClick={() => send({ type: "SET_EXPORTS", exports: yes })} className={`${chip} min-w-24 justify-center ${on ? chipOn : chipOff}`}>
                  {yes ? t.yes : t.notYet}
                </button>
              );
            })}
          </div>
          {exportsName && <div className="mt-2">{keep(exportsName)}</div>}
        </>
      );
    } else if (ask === "confirm") {
      question = (
        <>
          {heading(t.confirmQ)}
          <button type="button" onClick={() => send({ type: "GO" })} data-cta="home_plan" className={`mt-3 ${solid}`}>
            {t.go}
            <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <path d="M5 12h14M13 6l6 6-6 6" />
            </svg>
          </button>
        </>
      );
    }

    const asked = (a: "product" | "state" | "exports") => (a === "product" ? t.heading : a === "state" ? t.stateQ : t.exportsQ);
    return (
      <div ref={wrap} data-flow={at} data-ask={ask} data-voice-mode={ctx.voice ? "on" : "off"} className="mt-6 scroll-mt-3" inert={held} aria-busy={held}>
        {ctx.voice && ctx.turns.length > 0 && (
          <div ref={log} role="log" aria-label={t.voice.log} tabIndex={0} className="mb-3 max-h-24 space-y-3 overflow-y-auto overscroll-contain rounded-2xl border border-line bg-surface p-3" data-log>
            {ctx.turns.map((turn, i) => (
              <div key={i} data-turn={turn.ok ? "ok" : "not"}>
                <p className="text-sm text-muted">{asked(turn.asked)}</p>
                <div className="flex justify-end">
                  <p dir="auto" className="max-w-[85%] rounded-2xl rounded-br-md bg-soft px-4 py-2">
                    <span className="sr-only">{t.voice.youSaid}: </span>
                    {turn.heard}
                  </p>
                </div>
                {!turn.ok && <p className="text-right text-sm font-semibold text-warn">{t.voice.notUnderstood}</p>}
              </div>
            ))}
          </div>
        )}

        <section aria-labelledby="understood" className="rounded-2xl bg-soft px-4 py-2" data-summary>
          <h2 ref={understood} tabIndex={-1} id="understood" className="text-sm font-semibold text-muted">
            {t.understood}
          </h2>
          <ul className="divide-y divide-line">
            {fact("product", names || (pending ? pending.name : ""), () => send({ type: "EDIT", question: "product" }))}
            {known.stateAnswered && fact("state", stateName, () => send({ type: "EDIT", question: "state" }))}
            {exportsName && fact("exports", exportsName, () => send({ type: "EDIT", question: "exports" }))}
          </ul>
        </section>

        {/* keyed by the question, so the state box starts empty each time it is asked */}
        <section key={ask} aria-labelledby={`q-${ask}`} className="mt-7" data-question={ask}>
          {question}
        </section>
        {/* The line has its place from the start, so nothing moves when it is needed. It is said only if the move takes longer than a quarter of a second. */}
        <p role="status" className="mt-3 min-h-7 font-semibold text-muted">
          {held && (
            <span data-opening className="after-wait">
              {t.opening}
            </span>
          )}
        </p>
      </div>
    );
  }

  // boot, start, sending, and the microphone over them: the box.
  // On a first visit this is the static page: the box is drawn but waits until the saved answers are read.
  const count = progress(base.ctx.saved);
  const boxMessage = spent
    ? `${t.spent[spent]} ${t.spent.box}`
    : ctx.problem === "not_heard"
      ? voice.notHeard
      : ctx.problem === "voice_down"
        ? t.voice.downBox
        : ctx.problem === "mic_off"
          ? voice.micBlocked
          : ctx.problem && ctx.problem in t.problem
            ? t.problem[ctx.problem as keyof typeof t.problem]
            : "";
  const free = at === "start" || at === "unheard" || at === "mic_off"; // the person can type, pick or tap the chip
  return (
    <div data-flow={at} className="mt-6" aria-busy={held}>
      {/* The banner is in the static page too. Before the script runs, a small inline script in the layout
          has already marked <html> when a plan is saved, and the stylesheet shows or hides this from that mark. */}
      {/* On the way to the plan the screen is held as it was: a plan saved a moment ago must not bring the banner in. */}
      {(at === "boot" || hasSubject(base.ctx.saved)) && (
        <section aria-label={t.resumePlain} className="resume card mb-6 border-2 border-box-edge p-4" data-resume>
          <p className="font-semibold">{at === "boot" ? "\u00a0" : count ? t.resume.replace("{done}", String(count.done)).replace("{total}", String(count.total)) : t.resumePlain}</p>
          <div className="mt-2 flex flex-wrap items-center gap-x-5 gap-y-1">
            <button type="button" disabled={!free} onClick={() => send({ type: "CONTINUE" })} data-cta="home_continue" className={`${solid} btn-hold`}>
              {t.continue}
            </button>
            <button type="button" disabled={!free} onClick={() => send({ type: "START_AGAIN" })} className={quiet}>
              {t.startAgain}
            </button>
          </div>
        </section>
      )}

      <ProductPicker
        t={{ ...t, ...voice, cancel: t.voice.cancel }}
        src={src}
        busy={base.at === "sending" || held}
        // from a sentence the lookup line simply stays; from "Continue" the page says it is opening the plan
        opening={held && base.at !== "sending" ? t.opening : undefined}
        off={at === "boot"}
        mic={at === "listening" ? "listening" : at === "transcribing" ? "transcribing" : "idle"}
        seconds={mic.seconds}
        max={mic.max}
        said={ctx.voice ? ctx.text : ""}
        boxRef={box}
        onStart={begin}
        onPick={(product) => send({ type: "PICK", product })}
        onSend={(text) => send({ type: "SEND", text })}
        onMic={() => send({ type: "MIC" })}
        onStop={mic.stop}
        onCancel={() => send({ type: "CLOSE" })}
      >
        <p role="alert" data-problem={ctx.problem ?? ""} className={boxMessage ? "mt-3 rounded-xl bg-warn-bg px-4 py-3 text-warn" : "sr-only"}>
          {boxMessage}
        </p>

        <button
          type="button"
          disabled={!free}
          onClick={() => {
            begin();
            send({ type: "NO_BUSINESS" });
          }}
          data-cta="home_no_business"
          className={`mt-4 ${chip} ${chipOff} disabled:opacity-60`}
        >
          {t.noBusiness}
        </button>
      </ProductPicker>
    </div>
  );
}
