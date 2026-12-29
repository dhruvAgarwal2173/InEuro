// The routing of the public address https://www.dhruvagarwal.in/sarvam/ineuro/, as plain
// functions with no Cloudflare in them, so that `node --test` can run them (test/routing.test.js).
//
//   /sarvam/ineuro            -> 308 to /sarvam/ineuro/
//   /sarvam/ineuro/api/...    -> the Go API (env.API_ORIGIN), with /sarvam/ineuro/api taken off.
//                                Only /healthz, /e and /v1/... are passed on. /admin never is.
//                                A POST that another website made the browser send is refused.
//   /sarvam/ineuro/...        -> the static website (env.ASSETS)
//   anything else             -> left to the rest of www.dhruvagarwal.in, untouched
//
// The API is reached at ONE setting, API_ORIGIN: the Cloudflare Tunnel hostname of the laptop
// for the demo, the Fly.io address later. Nothing else changes when it moves.

export const DEFAULT_BASE = "/sarvam/ineuro";

// Sent with every page and file. HSTS is the zone's business and is not set here.
// The microphone is allowed for this site's own pages only (voice input).
export const SECURITY_HEADERS = {
  "X-Content-Type-Options": "nosniff",
  "Referrer-Policy": "strict-origin-when-cross-origin",
  "Permissions-Policy": "microphone=(self), camera=(), geolocation=(), payment=(), usb=()",
  "X-Frame-Options": "SAMEORIGIN",
};

// How long browsers and Cloudflare may keep a file, by its path under the base.
// Files under _next/static/ have a hash of their content in the name, so they never change.
// Pages, their data files (.txt) and the catalogue change with a new build: always ask again
// (pages), or after five minutes (catalogue).
export const CACHE_RULES = [
  { prefix: "/_next/static/", value: "public, max-age=31536000, immutable" },
  { prefix: "/catalog/", value: "public, max-age=300" },
];
export const CACHE_DEFAULT = "public, max-age=0, must-revalidate";

export function cacheControlFor(pathUnderBase) {
  for (const rule of CACHE_RULES) if (pathUnderBase.startsWith(rule.prefix)) return rule.value;
  return CACHE_DEFAULT;
}

// What the browser may send on to the API. Everything else is dropped, so nobody can type
// the headers the API trusts from us (the secret, the visitor's address, the place).
const FORWARDED_REQUEST_HEADERS = ["accept", "accept-language", "content-type", "cookie", "user-agent", "dnt", "sec-gpc", "range"];

// Of the browser's cookies only the visitor cookie is the API's business. The others belong
// to the rest of www.dhruvagarwal.in and are not sent off to the API's machine.
const VISITOR_COOKIE = "ineuro_vid";

export function visitorCookie(header) {
  return (header || "")
    .split(";")
    .map((pair) => pair.trim())
    .filter((pair) => pair.startsWith(VISITOR_COOKIE + "="))
    .join("; ");
}

// crossSite reports a request that a page on another website made the visitor's browser send.
// Such a POST would spend the visitor's network's allowance (and the site's) on someone else's
// say-so, so it is refused. Browsers say where a request comes from in Sec-Fetch-Site, which a
// page cannot set; older ones without it send Origin on every POST. A request with neither is
// not from a browser page (curl, a monitor) and is judged by the API's own limits.
export function crossSite(request) {
  const site = request.headers.get("Sec-Fetch-Site");
  if (site) return site !== "same-origin" && site !== "none";
  const origin = request.headers.get("Origin");
  return origin !== null && origin !== new URL(request.url).origin;
}

const API_METHODS = { "/healthz": ["GET", "HEAD"], "/e": ["POST"] };
const V1_METHODS = ["GET", "HEAD", "POST"];
const MAX_BODY = 4 * 1024 * 1024; // the API takes at most a 3 MB recording

function basePath(env) {
  const b = ((env && env.BASE_PATH) || DEFAULT_BASE).replace(/\/+$/, "");
  return b.startsWith("/") ? b : "/" + b;
}

function json(status, code, message, extra) {
  return new Response(JSON.stringify({ error: { code, message } }) + "\n", {
    status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store", ...SECURITY_HEADERS, ...(extra || {}) },
  });
}

// decide says what to do with a request, without doing it.
export function decide(url, method, env) {
  const base = basePath(env);
  const path = url.pathname;
  if (path === base) return { kind: "redirect", location: base + "/" + url.search };
  if (!path.startsWith(base + "/")) return { kind: "elsewhere" };
  const rest = path.slice(base.length); // "/en/", "/api/v1/plan", ...
  if (rest !== "/api" && !rest.startsWith("/api/")) return { kind: "asset", path: rest };

  const api = rest.slice("/api".length); // "/v1/plan"
  // Nothing odd in the path: no empty or dot segments, no encoded slash, backslash or dot.
  if (/\/\/|\\|%2f|%5c|%2e|\/\.{1,2}(\/|$)|[\u0000-\u001f]/i.test(api)) return { kind: "refuse", status: 404, code: "not_found" };
  let allowed = API_METHODS[api];
  if (!allowed && api.startsWith("/v1/") && api.length > "/v1/".length) allowed = V1_METHODS;
  if (!allowed) return { kind: "refuse", status: 404, code: "not_found" }; // includes /admin, / and anything new
  if (!allowed.includes(method)) return { kind: "refuse", status: 405, code: "method_not_allowed", allow: allowed.join(", ") };
  return { kind: "api", path: api + url.search };
}

// apiRequest builds what is sent to the API: the browser's own headers from a short list, plus
// what the API needs to know and can only learn from us.
export function apiRequest(request, target, env) {
  const base = basePath(env);
  const headers = new Headers();
  for (const name of FORWARDED_REQUEST_HEADERS) {
    let v = request.headers.get(name);
    if (name === "cookie") v = visitorCookie(v) || null;
    if (v !== null) headers.set(name, v);
  }
  const cf = request.cf || {};
  const set = (name, v) => {
    if (v !== undefined && v !== null && v !== "") headers.set(name, encodeURIComponent(String(v)));
  };
  headers.set("X-Proxy-Secret", env.PROXY_SECRET);
  const addr = request.headers.get("CF-Connecting-IP");
  if (addr) headers.set("X-Client-IP", addr);
  headers.set("X-Forwarded-Prefix", base);
  headers.set("X-Forwarded-Proto", "https");
  headers.set("X-Forwarded-Host", new URL(request.url).host);
  // Where Cloudflare places the address: country, region, city and network. Nothing finer
  // (no coordinates, no postal code): the API stores exactly these and no more.
  set("X-Geo-Country", cf.country || request.headers.get("CF-IPCountry"));
  set("X-Geo-Region", cf.region);
  set("X-Geo-City", cf.city);
  set("X-Geo-ASN", cf.asn);
  set("X-Geo-Network", cf.asOrganization);
  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  const init = { method: request.method, headers, redirect: "manual" };
  if (hasBody) {
    init.body = request.body; // passed on as it arrives; a recording is not held in memory here
    init.duplex = "half";
  }
  return { url: target, init };
}

// Cloudflare's own answers when the origin cannot be reached (tunnel down, laptop asleep).
// The API itself answers 502 in plain text when Sarvam fails; that is passed on as it is.
function originIsDown(res) {
  if (res.status === 530 || (res.status >= 520 && res.status <= 527)) return true;
  const type = res.headers.get("Content-Type") || "";
  return [502, 503, 504].includes(res.status) && type.startsWith("text/html");
}

const OFFLINE = "The service behind this page is not running right now. The pages and guides still work; search, voice and the plan will be back when it is.";

export async function handle(request, env, deps) {
  const url = new URL(request.url);
  const what = decide(url, request.method, env);
  switch (what.kind) {
    case "elsewhere":
      // Not ours: let the rest of the site answer, exactly as if this Worker were not here.
      return deps.fetch(request);
    case "redirect":
      return new Response(null, { status: 308, headers: { Location: what.location, ...SECURITY_HEADERS } });
    case "refuse":
      return json(what.status, what.code, what.status === 405 ? "Method not allowed." : "Not found.", what.allow ? { Allow: what.allow } : undefined);
    case "asset": {
      const res = await env.ASSETS.fetch(request);
      const out = new Response(res.body, res);
      for (const [k, v] of Object.entries(SECURITY_HEADERS)) out.headers.set(k, v);
      if (res.status === 200) out.headers.set("Cache-Control", cacheControlFor(what.path));
      return out;
    }
  }
  // the API
  let origin;
  try {
    origin = new URL(env.API_ORIGIN);
  } catch {
    origin = null;
  }
  // https always, so the secret never travels in the clear. The one exception is this computer itself,
  // for trying the Worker out with `wrangler dev` against a local API; a deployed Worker cannot reach it.
  const local = origin && origin.protocol === "http:" && (origin.hostname === "127.0.0.1" || origin.hostname === "localhost");
  if (!origin || !(origin.protocol === "https:" || local) || !env.PROXY_SECRET) {
    return json(500, "worker_misconfigured", "The site is not set up completely: API_ORIGIN (an https address) and the PROXY_SECRET secret are both needed.");
  }
  if (request.method === "POST" && crossSite(request)) return json(403, "cross_site", "This can only be used from the site's own pages.");
  if (Number(request.headers.get("Content-Length") || 0) > MAX_BODY) return json(413, "too_large", "That is too large to send.");
  const { url: target, init } = apiRequest(request, origin.origin + what.path, env);
  let res;
  try {
    res = await deps.fetch(target, { ...init, signal: AbortSignal.timeout(40_000) });
  } catch {
    return json(502, "api_offline", OFFLINE);
  }
  if (originIsDown(res)) return json(502, "api_offline", OFFLINE);
  const out = new Response(res.body, res); // status, body and headers (Set-Cookie included) as the API sent them
  for (const [k, v] of Object.entries(SECURITY_HEADERS)) if (!out.headers.has(k)) out.headers.set(k, v);
  if (!out.headers.has("Cache-Control")) out.headers.set("Cache-Control", "no-store");
  return out;
}

// headersFile is the `_headers` file for the static files. Cloudflare serves those without
// running this Worker (so they are free and do not count against the daily request limit),
// which means their headers have to be declared in a file beside them. Same values as above.
export function headersFile(base = DEFAULT_BASE) {
  const lines = [`${base}/*`, ...Object.entries(SECURITY_HEADERS).map(([k, v]) => `  ${k}: ${v}`)];
  for (const rule of CACHE_RULES) lines.push(`${base}${rule.prefix}*`, `  Cache-Control: ${rule.value}`);
  return lines.join("\n") + "\n";
}
