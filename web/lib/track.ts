// First-party usage tracker. No cookies, no storage, no identifiers:
// the session id lives in this module variable and dies with the tab.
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
let queue: TrackEvent[] = [];
let sid = "";
let lang = "";

function optedOut(): boolean {
  const n = navigator as Navigator & { globalPrivacyControl?: boolean };
  return n.doNotTrack === "1" || n.globalPrivacyControl === true;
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
  // pathname only: never the query string or hash
  const e = { name, screen: location.pathname, step, ts: Date.now(), dur_ms: 0, props };
  queue.push(e);
  return e;
}
