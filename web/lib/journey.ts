// Remembers which set of steps the visitor is following, so every page can offer
// "back to your steps" and "next". Kept for the browser tab only (sessionStorage).
import { KEYS } from "./paths";

export interface Place {
  id: string; // journey id
  step: number; // index of the step the visitor opened
}

const KEY = KEYS.journey;
let place: Place | null | undefined;

export function getPlace(): Place | null {
  if (place !== undefined) return place;
  try {
    const raw = sessionStorage.getItem(KEY);
    place = raw ? (JSON.parse(raw) as Place) : null;
  } catch {
    place = null;
  }
  return place;
}

export function setPlace(p: Place | null) {
  place = p;
  try {
    if (p) sessionStorage.setItem(KEY, JSON.stringify(p));
    else sessionStorage.removeItem(KEY);
  } catch {}
}
