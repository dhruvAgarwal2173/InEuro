"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useLayoutEffect, useReducer, useRef, useState } from "react";
import { apiBase } from "./api";
import { effect, initial, planRequest, prepares, readIntake, readSpent, shareQuery, transition, type At, type Event, type Flow, type Page } from "./flow";
import { base, inside } from "./paths";
import { fetchPlan, peek, visit, warm, whenIdle } from "./planCache";
import { summary, type PlanResponse } from "./planApi";
import { readProfile, setProfile } from "./profile";
import { take, type Take } from "./recorder";
import { track } from "./track";

// Before the first paint in the browser; a plain effect where there is no browser.
const useBeforePaint = typeof window === "undefined" ? useEffect : useLayoutEffect;

const REFRESH_AFTER_MS = 60 * 1000; // a plan drawn from memory older than this is read again behind the page
const GOTO_WAIT_MS = 1500; // the longest the home page holds still while the plan is fetched
const VOICE_TIMEOUT_MS = 20000;
const INTAKE_TIMEOUT_MS = 30000;

// A paid route that answers 402 says whose allowance is used up (docs/DEPLOY.md). The page says so in
// plain words and asks nothing again by itself; every other failure stays "cannot ... right now".
const spent = async (res: Response) => (res.status === 402 ? readSpent(402, await res.json().catch(() => null)) : undefined);

/** Today on this device, YYYY-MM-DD. The machine has no clock: every event that dates a tick carries this. */
export const today = () => new Date().toLocaleDateString("en-CA");

type Step = { now: Flow; was: Flow };
const step = (s: Step, e: Event | { type: "@again" }): Step => {
  if (e.type === "@again") return { now: initial, was: s.now };
  const next = transition(s.now, e);
  return next === s.now ? s : { now: next, was: s.now };
};

export interface Mic {
  /** whole seconds since the recording began */
  seconds: number;
  /** the longest this recording may run, in seconds */
  max: number;
  /** "Stop and send" */
  stop(): void;
}

// The only code that lets the flow machine (lib/flow.ts) touch storage, the network, the microphone
// and the router. It decides nothing: it sends events in, and carries out what the machine asks for.
export function useFlow(
  page: Page,
  lang: string,
): {
  flow: Flow;
  /** the state before the last change: `to_plan` holds that screen still */
  was: Flow;
  send: (event: Event) => void;
  plan: PlanResponse | null;
  mic: Mic;
  /** back to `boot`, then INIT with the address as it is now (docs/FLOW.md 2.7) */
  again: () => void;
  /** true when this page was reached by a move inside the site */
  arrived: boolean;
} {
  const [{ now: flow, was }, dispatch] = useReducer(step, { now: initial, was: initial });
  const send = dispatch as (event: Event) => void;
  const [plan, setPlan] = useState<PlanResponse | null>(null); // the full answer; the machine keeps only its summary
  const [round, setRound] = useState(0);
  const [seconds, setSeconds] = useState(0);
  const [max, setMax] = useState(30);
  const router = useRouter();
  const before = useRef<At>("boot");
  const clip = useRef<Blob | null>(null); // the audio just recorded. Memory only, dropped after one use.
  const recording = useRef<Take | null>(null);
  const [arrived] = useState(() => visit.inside);
  const want = useRef(""); // the plan request this page is showing
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const again = useCallback(() => {
    dispatch({ type: "@again" });
    setRound((r) => r + 1);
  }, []);

  // Before the first paint, so a move inside the site never paints the waiting screen.
  useBeforePaint(() => {
    const p = readProfile();
    const q = new URLSearchParams(location.search);
    const unchecked = page === "plan" && visit.unchecked;
    if (page === "plan") visit.unchecked = false;
    send({
      type: "INIT",
      page,
      lang,
      saved: { stage: p.stage, state: p.state, products: p.products, done: p.done, plan: p.plan },
      query: { code: q.get("code") ?? undefined, stage: q.get("stage") ?? undefined, state: q.get("state") ?? undefined, change: q.get("change") ?? undefined, done: q.get("done") ?? undefined },
      on: today(),
      unchecked,
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, lang, round]);

  useEffect(() => {
    if (page === "home") router.prefetch(`/${lang}/plan/`); // the next page, fetched ahead while the questions are answered
    if (page !== "plan") return;
    // Back or Forward between two plan addresses keeps this page: read the address again.
    const moved = () => inside(location.pathname) === `/${lang}/plan/` && again();
    addEventListener("popstate", moved);
    return () => removeEventListener("popstate", moved);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, lang]);

  // What the machine saves goes to the profile. Never iec or checked: IecCheck owns those.
  // Declared before the effects below, so what was saved is written before a move to /plan starts.
  const saved = flow.ctx.saved;
  useBeforePaint(() => {
    if (flow.at === "boot") return;
    setProfile({ stage: saved.stage, state: saved.state, products: saved.products, done: saved.done, plan: saved.plan });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [saved]);

  // The address people copy: under the base path. A plan opened from a link keeps the sender's ticks in it, so a
  // reload shows the same thing; once it is this device's plan the ticks leave the address (FLOW.md 2.7).
  const { shared, theirs } = flow.ctx;
  useBeforePaint(() => {
    if (flow.at === "plan_ready" || flow.at === "plan_hold") history.replaceState(null, "", base(`/${lang}/plan/?${shareQuery(flow.ctx.draft, theirs)}`));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [flow.at, shared]);

  // On entering a state: the one request, recording or page move it needs.
  useBeforePaint(() => {
    const from = before.current;
    before.current = flow.at;
    if (flow.at === from) return; // `again()` can land in the state it left
    if (flow.at === "to_plan" && from !== "start") track("profile_confirmed");
    if (flow.at === "plan_ready") track("results_viewed");
    if (flow.at === "unheard" && flow.ctx.problem === "not_heard") track("voice_no_speech");
    if ((flow.at === "unheard" && flow.ctx.problem === "voice_down") || flow.at === "mic_off") track("voice_failed");
    if (flow.at === "listening" && from === "unheard") track("voice_retried");

    const todo = effect(flow);
    if (!todo) return;

    if (todo.type === "goto") {
      // Hold this screen until the plan is in memory, so the plan page can draw it at once. Never for long.
      const body = flow.ctx.draft.stage === "no_business" ? null : planRequest(flow.ctx);
      let gone = false;
      const go = () => {
        if (gone) return;
        gone = true;
        visit.unchecked = flow.ctx.unchecked;
        router.push(`/${lang}/${todo.path}`);
      };
      if (!body) {
        go();
        return;
      }
      void fetchPlan(body).then(go);
      const late = setTimeout(go, GOTO_WAIT_MS);
      return () => {
        gone = true; // the person left by another link: no move to /plan behind their back
        clearTimeout(late);
      };
    }

    if (todo.type === "plan") {
      const hit = peek(todo.body);
      const k = JSON.stringify(todo.body);
      want.current = k;
      const current = () => alive.current && want.current === k; // not after the page has moved on to another plan
      const show = (answer: PlanResponse) => {
        setPlan(answer);
        send({ type: "PLAN_OK", plan: summary(answer) });
      };
      if (hit) {
        show(hit.answer); // from memory: drawn before the first paint
        // read again behind the page (row 63). A failure there changes nothing.
        if (hit.ageMs > REFRESH_AFTER_MS) void fetchPlan(todo.body, true).then((r) => current() && r.ok && show(r.answer));
      } else {
        void fetchPlan(todo.body).then((r) => {
          if (!current()) return;
          if (r.ok) show(r.answer);
          else send({ type: "PLAN_FAIL", reason: r.reason });
        });
      }
      return;
    }

    if (todo.type === "listen") {
      const { auto } = todo;
      // A listen nobody tapped for is never opened behind a hidden page: the person spoke, switched away while the
      // words were written down, and the next question would have recorded the room they are no longer watching.
      if (auto && document.visibilityState === "hidden") {
        send({ type: "CLOSE" });
        return;
      }
      let tick: ReturnType<typeof setInterval> | undefined;
      setSeconds(0);
      setMax(Math.round(todo.maxMs / 1000));
      const t = take(
        { auto, maxMs: todo.maxMs },
        {
          started: () => {
            if (!auto) track("voice_started");
            tick = setInterval(() => setSeconds((s) => s + 1), 1000);
          },
          clip: (audio) => {
            clip.current = audio;
            send({ type: "CLIP" });
          },
          quiet: () => send({ type: "QUIET" }),
          // a listen nobody tapped for never ends in an error: the question stays, with its mic button
          noMic: () => send(auto ? { type: "CLOSE" } : { type: "MIC_OFF" }),
          deaf: () => send({ type: "CLOSE" }),
        },
      );
      recording.current = t;
      const hidden = () => document.visibilityState === "hidden" && send({ type: "CLOSE" });
      document.addEventListener("visibilitychange", hidden);
      return () => {
        // leaving `listening` for any reason: the microphone is closed. After CLIP this does nothing.
        t.cancel();
        recording.current = null;
        clearInterval(tick);
        document.removeEventListener("visibilitychange", hidden);
      };
    }

    const stop = new AbortController();
    const late = setTimeout(() => stop.abort(), todo.type === "voice" ? VOICE_TIMEOUT_MS : INTAKE_TIMEOUT_MS);
    let live = true;
    (async () => {
      let next: Event = todo.type === "voice" ? { type: "VOICE_FAIL" } : { type: "INTAKE_FAIL" };
      try {
        if (todo.type === "voice") {
          const audio = clip.current;
          clip.current = null;
          if (audio) {
            const res = await fetch(`${apiBase()}/v1/intake/voice`, { method: "POST", headers: { "Content-Type": (audio.type || "audio/webm").split(";")[0] }, body: audio, signal: stop.signal });
            if (res.ok) {
              const heard = await res.json();
              next = { type: "HEARD", text: typeof heard?.text === "string" ? heard.text : "", spokenIn: typeof heard?.language === "string" ? heard.language : "" };
            } else next = { type: "VOICE_FAIL", spent: await spent(res) };
          }
        } else {
          const res = await fetch(`${apiBase()}/v1/intake`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(todo.body), signal: stop.signal });
          if (res.ok) next = { type: "INTAKE_OK", facts: readIntake(await res.json()) };
          else next = { type: "INTAKE_FAIL", spent: await spent(res) };
        }
      } catch {}
      clearTimeout(late);
      if (live) send(next);
    })();
    return () => {
      live = false;
      clearTimeout(late);
      stop.abort();
    };
    // Only entering a state starts its effect: the context it reads was set by the same transition.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [flow.at]);

  // Getting the plan ready while the person is still answering (docs/FLOW.md 2.7). No paid call: /v1/plan reads the database only.
  const draft = flow.ctx.draft;
  useEffect(() => {
    if (page !== "home") return;
    const bodies = prepares(flow);
    if (!bodies.length) return;
    return whenIdle(() => bodies.forEach(warm));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, flow.at, draft]);

  return { flow, was, send, plan, mic: { seconds, max, stop: () => recording.current?.stop() }, again, arrived };
}
