// One recording of one spoken answer (docs/FLOW.md 2.7). It opens the microphone, records until the
// speaker pauses, nobody speaks, the time limit passes or `stop()` is called, and then reports exactly
// one ending. It can never loop: each call is one recording, and the caller decides whether to call again.
// The hearing itself (pause detection, nobody-spoke check, tones) is lib/listen.ts, as the old search used it.
import { apiBase } from "./api";
import { defaultTimes, listen, type Ears, type VoiceTimes } from "./listen";

export interface Take {
  /** "Stop and send": end the recording now. */
  stop(): void;
  /** Close the microphone and drop the audio. No ending is reported after this. */
  cancel(): void;
}
export interface TakeEnds {
  /** the microphone is open and recording is about to begin */
  started(): void;
  /** speech was recorded */
  clip(audio: Blob): void;
  /** nobody spoke: there is nothing to send */
  quiet(): void;
  /** no microphone: permission refused, no device, or no recorder in this browser */
  noMic(): void;
  /** this browser gives no sound level, so a listen nobody asked for by tapping would never know when to end */
  deaf(): void;
}

// How long a pause ends a recording. An administrator can change it; read once per page.
let times: Promise<VoiceTimes> | null = null;
function voiceTimes(): Promise<VoiceTimes> {
  times ??= (async () => {
    try {
      const stop = new AbortController();
      const late = setTimeout(() => stop.abort(), 1500);
      const v = await (await fetch(apiBase() + "/v1/settings", { signal: stop.signal })).json();
      clearTimeout(late);
      if (Number.isFinite(v.voice_silence_ms) && Number.isFinite(v.voice_no_speech_ms)) return { voice_silence_ms: v.voice_silence_ms, voice_no_speech_ms: v.voice_no_speech_ms };
    } catch {}
    return defaultTimes;
  })();
  return times;
}

// A phone lets a page start reading sound only from a tap. The reader made inside the first tap on the
// mic is kept, so the listens the page opens by itself afterwards can use it.
let reader: AudioContext | null = null;
function readerFromTap() {
  try {
    const Ctx = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctx) return;
    if (!reader || reader.state === "closed") reader = new Ctx();
    void reader.resume();
  } catch {
    reader = null;
  }
}

export function take(opts: { auto: boolean; maxMs: number }, on: TakeEnds): Take {
  let over = false; // cancelled, or an ending was reported
  let rec: MediaRecorder | null = null;
  let stream: MediaStream | null = null;
  let ears: Ears | null = null;
  let limit: ReturnType<typeof setTimeout> | undefined;
  let stopEarly = false; // "Stop and send" was tapped during the start tone
  const release = () => {
    clearTimeout(limit);
    stream?.getTracks().forEach((t) => t.stop());
    ears?.close();
    stream = null;
    ears = null;
  };

  (async () => {
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
      over = true;
      return on.noMic();
    }
    if (!opts.auto) readerFromTap();
    let got: MediaStream;
    try {
      got = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch {
      if (!over) {
        over = true;
        on.noMic();
      }
      return;
    }
    stream = got;
    if (over) return release();
    const t = await voiceTimes();
    if (over) return release();

    try {
      const type = ["audio/webm;codecs=opus", "audio/webm", "audio/mp4", "audio/ogg"].find((m) => MediaRecorder.isTypeSupported(m));
      const r = new MediaRecorder(got, type ? { mimeType: type } : undefined);
      const parts: Blob[] = [];
      const end = () => r.state === "recording" && r.stop();
      const e = listen(got, t, { finished: end, nobodySpoke: end }, reader ?? undefined);
      ears = e;
      r.ondataavailable = (ev) => ev.data.size && parts.push(ev.data);
      r.onstop = () => {
        const spoke = e.spoke();
        const working = e.working;
        if (!over) void e.cue("end");
        release();
        if (over) return;
        over = true;
        if (working && !spoke) return on.quiet(); // nobody spoke: nothing is sent to the speech service
        on.clip(new Blob(parts, { type: r.mimeType || "audio/webm" }));
      };
      rec = r;
      on.started();
      await e.cue("start"); // the tone ends before recording begins, so it is not in the clip
      if (over) return release();
      if (opts.auto && !e.working) {
        over = true;
        release();
        return on.deaf();
      }
      r.start();
      e.begin();
      limit = setTimeout(end, opts.maxMs);
      if (stopEarly) end();
    } catch {
      // A recorder this browser will not start. The microphone is open by now: close it and report one ending,
      // so the page never sits on "Listening…" with a live microphone and nothing being recorded.
      release();
      if (over) return;
      over = true;
      on.noMic();
    }
  })();

  return {
    stop() {
      if (rec?.state === "recording") rec.stop();
      else stopEarly = true;
    },
    cancel() {
      if (over) return;
      over = true;
      try {
        if (rec?.state === "recording") rec.stop();
      } catch {}
      release(); // the microphone is closed now, not when the recorder gets round to saying it has stopped
    },
  };
}
