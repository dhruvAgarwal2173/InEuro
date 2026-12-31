// Where the site sits on its address, and the names it keeps things under on the device.
//
// NEXT_PUBLIC_BASE_PATH is set only for the public build (deploy/build-site.sh sets "/sarvam/ineuro").
// next.config.ts hands it to Next.js, which then puts it in front of every <Link>, router move, script,
// font and icon by itself. The few addresses written by hand must go through base(): a plain <a href>,
// a fetch() of one of the site's own files, history.pushState / replaceState and location.replace.
// Unset (local development) it is "", and every address is what it was.
//
// No React and no browser in this file, so the inline scripts and the tests can use it.

/** "/sarvam/ineuro/" -> "/sarvam/ineuro"; "", "/" and undefined -> "". */
export function trimBase(value: string | undefined): string {
  return (value || "").replace(/\/+$/, "");
}

export const BASE = trimBase(process.env.NEXT_PUBLIC_BASE_PATH);

/**
 * The address the public site is on, without the base path: "https://www.dhruvagarwal.in". Only link previews
 * need it (lib/preview.ts), because the apps that draw them take whole addresses. Set NEXT_PUBLIC_SITE_URL to
 * build for another address.
 */
export const ORIGIN = trimBase(process.env.NEXT_PUBLIC_SITE_URL) || "https://www.dhruvagarwal.in";

/** A path of this site ("/en/plan/") as the browser must ask for it. */
export function base(path: string, at: string = BASE): string {
  return at + path;
}

/** The other way: the browser's `location.pathname` as a path of this site. A path outside the site comes back as it is. */
export function inside(pathname: string, at: string = BASE): string {
  if (!at) return pathname;
  if (pathname === at) return "/";
  return pathname.startsWith(at + "/") ? pathname.slice(at.length) : pathname;
}

/** The same page in another language. `pathname` is the one Next.js gives, which never has the base path. */
export function inLanguage(pathname: string | null, lang: string, code: string): string {
  return `/${code}${(pathname || `/${lang}/`).replace(/^\/[^/]+/, "")}`;
}

// On the public address the site shares its origin, and so its storage, with the rest of
// www.dhruvagarwal.in. Every name carries the site's own prefix so that neither overwrites the other.
export const KEYS = {
  lang: "ineuro:lang", // localStorage: the language chosen in the header
  profile: "ineuro:profile", // localStorage: the saved answers and plan (lib/profile.ts)
  notice: "ineuro:notice", // localStorage: the first-visit notice has been seen
  journey: "ineuro:journey", // sessionStorage: the set of steps being followed (lib/journey.ts)
  intake: "ineuro:intake", // sessionStorage
} as const;

/** What the two lasting keys were called before they had a prefix. */
type Kept = "lang" | "profile";
interface Store {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

/**
 * Reads a lasting key. A value saved under the old plain name is copied to the new one the first time,
 * unchanged, so a plan saved before the rename is still there. Only where the site has the address to
 * itself (no base path): under a base path a plain "profile" or "lang" belongs to the other site and
 * is never read. The old value is left where it was.
 */
export function stored(name: Kept, store: Store = localStorage, at: string = BASE): string | null {
  const now = store.getItem(KEYS[name]);
  if (now !== null || at) return now;
  const old = store.getItem(name);
  if (old !== null) store.setItem(KEYS[name], old);
  return old;
}

/** `stored(name)` as an expression for an inline script that runs before the page's own code. */
export function storedJs(name: Kept, at: string = BASE): string {
  const key = JSON.stringify(KEYS[name]);
  if (at) return `localStorage.getItem(${key})`;
  return `(function(k,o){var v=localStorage.getItem(k);if(v===null&&(v=localStorage.getItem(o))!==null)localStorage.setItem(k,v);return v})(${key},${JSON.stringify(name)})`;
}
