// Listens to the microphone while a voice message is recorded, to do three things:
//  - notice when the speaker has finished, so the recording can stop by itself;
//  - notice when nobody spoke at all, so an empty clip is never sent (and never paid for);
//  - give a very soft tone and a short vibration when listening starts and when it ends.
// Nothing here leaves the device. If the browser cannot do it, `working` is false and the
// caller records exactly as before. `working` is also false while the sound reader is not running
// (a phone pauses one that was not started from a tap): a paused reader reads silence, and that
// must not be taken for "nobody spoke".

export interface VoiceTimes {
  /** quiet time after speech that ends the recording, in ms; 0 = never stop by itself */
  voice_silence_ms: number;
  /** how long to wait for a first word before giving up, in ms; 0 = wait until the time limit */
  voice_no_speech_ms: number;
}
export const defaultTimes: VoiceTimes = { voice_silence_ms: 2000, voice_no_speech_ms: 8000 };

const FRAME_MS = 80;
const SPEECH_MS = 240; // this much sound above the room's own noise counts as someone speaking
const SETTLE_MS = 250; // the tap on the button and the start tone are not speech

export interface Ears {
  readonly working: boolean;
  /** start judging; call when the recorder starts */
  begin(): void;
  /** true once someone has spoken */
  spoke(): boolean;
  /** a soft tone and a short vibration; resolves when the tone has finished */
  cue(kind: "start" | "end"): Promise<void>;
  close(): void;
}

/** `shared` is a sound reader the caller keeps between recordings; it is used and left open. */
export function listen(stream: MediaStream, times: VoiceTimes, on: { finished: () => void; nobodySpoke: () => void }, shared?: AudioContext): Ears {
  let ctx: AudioContext | null = null;
  let analyser: AnalyserNode | null = null;
  let source: MediaStreamAudioSourceNode | null = null;
  let timer: ReturnType<typeof setInterval> | undefined;
  let speechMs = 0;
  let spoke = false;
  let wasWorking = false;
  try {
    const Ctx = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (shared && shared.state !== "closed") ctx = shared;
    else if (Ctx) ctx = new Ctx();
    if (ctx) {
      analyser = ctx.createAnalyser();
      analyser.fftSize = 1024;
      source = ctx.createMediaStreamSource(stream);
      source.connect(analyser); // not connected to the speakers: nothing is played back
    }
  } catch {
    ctx = null;
    analyser = null;
  }

  function begin() {
    if (!analyser) return;
    const node = analyser;
    const buf = new Float32Array(node.fftSize);
    const started = performance.now();
    let floor = 0.01; // the loudness of the room, learned as we go
    let lastVoice = 0;
    let done = false;
    timer = setInterval(() => {
      if (done || ctx?.state !== "running") return; // a paused reader reads silence: judge nothing
      const now = performance.now() - started;
      node.getFloatTimeDomainData(buf);
      let sum = 0;
      for (let i = 0; i < buf.length; i++) sum += buf[i] * buf[i];
      const level = Math.sqrt(sum / buf.length);
      if (now < SETTLE_MS) return;
      // the room's noise is whatever the quietest moments sound like; it may drift up slowly
      floor = level < floor ? level : floor * 0.995 + level * 0.005;
      const loud = level > Math.max(0.012, floor * 3);
      if (loud) {
        speechMs += FRAME_MS;
        lastVoice = now;
        if (speechMs >= SPEECH_MS) spoke = true;
      } else if (!spoke) {
        speechMs = Math.max(0, speechMs - FRAME_MS / 2); // a single click or bump does not add up to speech
      }
      if (spoke && times.voice_silence_ms > 0 && now - lastVoice >= times.voice_silence_ms) {
        done = true;
        on.finished();
      } else if (!spoke && times.voice_no_speech_ms > 0 && now >= times.voice_no_speech_ms) {
        done = true;
        on.nobodySpoke();
      }
    }, FRAME_MS);
  }

  function cue(kind: "start" | "end"): Promise<void> {
    try {
      navigator.vibrate?.(kind === "start" ? 15 : [10, 60, 10]); // one short tick to start, two to end
    } catch {
      /* no vibration on this device */
    }
    const c = ctx;
    if (!c) return Promise.resolve();
    try {
      void c.resume();
      const t0 = c.currentTime + 0.01;
      const osc = c.createOscillator();
      const gain = c.createGain();
      const [from, to] = kind === "start" ? [587, 784] : [784, 587]; // rising to start, falling to end
      osc.type = "sine";
      osc.frequency.setValueAtTime(from, t0);
      osc.frequency.exponentialRampToValueAtTime(to, t0 + 0.09);
      // very soft, with a smooth start and finish so there is no click
      gain.gain.setValueAtTime(0.0001, t0);
      gain.gain.exponentialRampToValueAtTime(0.03, t0 + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.0001, t0 + 0.12);
      osc.connect(gain).connect(c.destination);
      osc.start(t0);
      osc.stop(t0 + 0.13);
    } catch {
      return Promise.resolve();
    }
    return new Promise((done) => setTimeout(done, 150));
  }

  return {
    get working() {
      return analyser ? ctx?.state === "running" : wasWorking; // after close(): as it was when it closed
    },
    begin,
    spoke: () => spoke,
    cue,
    close() {
      clearInterval(timer);
      const c = ctx;
      wasWorking = !!analyser && c?.state === "running";
      try {
        source?.disconnect();
      } catch {}
      source = null;
      ctx = null;
      analyser = null;
      if (c && c !== shared) setTimeout(() => void c.close().catch(() => {}), 400); // after the end tone
    },
  };
}
