// First-party usage tracker. This script sets no cookie and keeps nothing on the device: the session id
// lives in this module variable and dies with the tab. The API that takes the batch sets one cookie of its
// own, `ineuro_vid` (HttpOnly, so no script can read it), and notes the network address and what the
// browser says about itself. What is kept, why and for how long is on the site's privacy page.
// A browser that sends Do Not Track or Global Privacy Control sends nothing from here at all.
type Props = Record<string, string | number>;
export interface TrackEvent {
  name: string;
  screen: string;
  step: string;
  ts: number;
  dur_ms: number;
  props: Props;
}

import { apiBase } from "./api";
import { inside } from "./paths";
let queue: TrackEvent[] = [];
let sid = "";
let lang = "";

function optedOut(): boolean {
  const n = navigator as Navigator & { globalPrivacyControl?: boolean };
  return n.doNotTrack === "1" || n.globalPrivacyControl === true;
}

export interface Device {
  screenW?: number;
  screenH?: number;
  viewportW?: number;
  viewportH?: number;
  memory?: number;
  tz?: string;
}

/**
 * What only the browser knows about the device, in the shape the API takes (docs/DEPLOY.md, "What the
 * tracker should send"). These six and nothing else: no canvas, fonts, plugins, battery or audio.
 * A value the browser does not give is left out. Pure.
 */
export function clientFields(d: Device): Record<string, number | string> {
  const out: Record<string, number | string> = {};
  const px = (key: string, v: number | undefined) => {
    if (typeof v === "number" && v >= 1 && v <= 20000) out[key] = Math.round(v);
  };
  px("screen_w", d.screenW);
  px("screen_h", d.screenH);
  px("viewport_w", d.viewportW);
  px("viewport_h", d.viewportH);
  if (typeof d.memory === "number" && d.memory >= 0.25 && d.memory <= 64) out.memory_gb = d.memory;
  if (d.tz && /^[A-Za-z][A-Za-z0-9_+-]*(\/[A-Za-z0-9_+-]+){0,2}$/.test(d.tz)) out.tz = d.tz;
  return out;
}

function device(): Device {
  let tz: string | undefined;
  try {
    tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
  } catch {}
  return { screenW: screen.width, screenH: screen.height, viewportW: innerWidth, viewportH: innerHeight, memory: (navigator as Navigator & { deviceMemory?: number }).deviceMemory, tz };
}

function flush() {
  if (!queue.length) return;
  const w = innerWidth;
  const conn = (navigator as Navigator & { connection?: { effectiveType?: string } }).connection;
  const body = JSON.stringify({
    sid,
    lang,
    app: process.env.NEXT_PUBLIC_APP_VERSION,
    device: w < 768 ? "mobile" : w < 1024 ? "tablet" : "desktop",
    conn: conn?.effectiveType || "",
    client: clientFields(device()),
    // `consent` is left out: the site does not ask, so the administrator's setting decides (analytics_visitor_data)
    events: queue,
  });
  queue = [];
  navigator.sendBeacon(apiBase() + "/e", new Blob([body], { type: "text/plain" }));
}

export function setLang(l: string) {
  lang = l;
}

export function track(name: string, props: Props = {}, step = ""): TrackEvent | undefined {
  if (typeof window === "undefined" || optedOut()) return;
  if (!sid) {
    sid = Array.from(crypto.getRandomValues(new Uint32Array(2)), (n) => n.toString(36)).join("");
    setInterval(flush, 1e4);
    addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") flush();
    });
  }
  // pathname only, as a path of this site (no base path): never the query string or hash
  const e = { name, screen: inside(location.pathname), step, ts: Date.now(), dur_ms: 0, props };
  queue.push(e);
  return e;
}
