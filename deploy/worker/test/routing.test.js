// The Worker's routing, run with plain Node: `node --test test/*.test.js` (from deploy/worker). No wrangler, no network.
import { test } from "node:test";
import assert from "node:assert/strict";
import { decide, handle, apiRequest, cacheControlFor, headersFile, visitorCookie, SECURITY_HEADERS } from "../src/routing.js";

const SITE = "https://www.dhruvagarwal.in";
const env = (extra = {}) => ({
  BASE_PATH: "/sarvam/ineuro",
  API_ORIGIN: "https://ineuro-api.dhruvagarwal.in",
  PROXY_SECRET: "s3cret-s3cret-s3cret-s3cret",
  ASSETS: { fetch: async (req) => new Response("asset:" + new URL(req.url).pathname, { status: 200, headers: { "Content-Type": "text/html" } }) },
  ...extra,
});

// what the Worker would send to the API, and a canned answer
function upstream(answer = () => new Response('{"ok":true}', { status: 200, headers: { "Content-Type": "application/json" } })) {
  const calls = [];
  return { calls, fetch: async (input, init) => (calls.push({ input, init }), answer(input, init)) };
}

function request(path, init = {}, cf) {
  const req = new Request(SITE + path, init.body ? { duplex: "half", ...init } : init);
  if (cf) Object.defineProperty(req, "cf", { value: cf });
  return req;
}

const kind = (path, method = "GET") => decide(new URL(SITE + path), method, env());

test("the address without its final slash is sent to the one with it", async () => {
  const res = await handle(request("/sarvam/ineuro?x=1"), env(), upstream());
  assert.equal(res.status, 308);
  assert.equal(res.headers.get("Location"), "/sarvam/ineuro/?x=1");
});

test("pages and files come from the static site, with the path untouched", async () => {
  for (const path of ["/sarvam/ineuro/", "/sarvam/ineuro/en/", "/sarvam/ineuro/hi/schemes/rodtep/", "/sarvam/ineuro/_next/static/chunks/a1b2.js", "/sarvam/ineuro/catalog/en/schemes.json", "/sarvam/ineuro/apiary/"]) {
    const up = upstream();
    const res = await handle(request(path), env(), up);
    assert.equal(await res.text(), "asset:" + path, path);
    assert.equal(up.calls.length, 0, path + " must not reach the API");
    for (const [k, v] of Object.entries(SECURITY_HEADERS)) assert.equal(res.headers.get(k), v, path + " " + k);
  }
});

test("the home page is the site's own index page, which remembers the visitor's language", () => {
  // web/app/(root)/page.tsx forwards to the language chosen earlier, or to /en/. The Worker
  // does not redirect to a language itself: that would forget the choice.
  assert.deepEqual(kind("/sarvam/ineuro/"), { kind: "asset", path: "/" });
});

test("hashed files are kept for a year, pages are always checked, the catalogue for five minutes", () => {
  assert.equal(cacheControlFor("/_next/static/chunks/a1b2.js"), "public, max-age=31536000, immutable");
  assert.equal(cacheControlFor("/_next/static/media/font.woff2"), "public, max-age=31536000, immutable");
  assert.equal(cacheControlFor("/en/"), "public, max-age=0, must-revalidate");
  assert.equal(cacheControlFor("/en/index.txt"), "public, max-age=0, must-revalidate");
  assert.equal(cacheControlFor("/catalog/hi/schemes.json"), "public, max-age=300");
});

test("a missing page keeps the 404 status and is not cached as a page", async () => {
  const e = env({ ASSETS: { fetch: async () => new Response("not here", { status: 404, headers: { "Cache-Control": "no-store" } }) } });
  const res = await handle(request("/sarvam/ineuro/_next/static/gone.js"), e, upstream());
  assert.equal(res.status, 404);
  assert.equal(res.headers.get("Cache-Control"), "no-store");
});

test("the _headers file for the static files says the same as the Worker", () => {
  const file = headersFile("/sarvam/ineuro");
  assert.match(file, /^\/sarvam\/ineuro\/\*\n {2}X-Content-Type-Options: nosniff\n/);
  assert.match(file, /Permissions-Policy: microphone=\(self\)/);
  assert.match(file, /\/sarvam\/ineuro\/_next\/static\/\*\n {2}Cache-Control: public, max-age=31536000, immutable\n/);
  assert.match(file, /\/sarvam\/ineuro\/catalog\/\*\n {2}Cache-Control: public, max-age=300\n/);
  assert.doesNotMatch(file, /Strict-Transport-Security/); // the zone's business
});

test("anything outside the path is left to the rest of the site", async () => {
  for (const path of ["/", "/about", "/sarvam", "/sarvam/", "/sarvam/ineuro-old/", "/sarvam/ineurox", "/SARVAM/INEURO/"]) {
    const up = upstream(() => new Response("the existing site"));
    const res = await handle(request(path), env(), up);
    assert.equal(await res.text(), "the existing site", path);
    assert.equal(up.calls[0].input.url, SITE + path, "passed on unchanged");
    assert.equal(up.calls[0].init, undefined);
  }
});

test("API calls go to API_ORIGIN with the prefix taken off and the query kept", async () => {
  for (const [path, method, want] of [
    ["/sarvam/ineuro/api/healthz", "GET", "/healthz"],
    ["/sarvam/ineuro/api/e", "POST", "/e"],
    ["/sarvam/ineuro/api/v1/plan", "POST", "/v1/plan"],
    ["/sarvam/ineuro/api/v1/settings", "GET", "/v1/settings"],
    ["/sarvam/ineuro/api/v1/deals/eu/lookup?q=cotton%20t-shirts&words=1", "GET", "/v1/deals/eu/lookup?q=cotton%20t-shirts&words=1"],
    ["/sarvam/ineuro/api/v1/intake/voice", "POST", "/v1/intake/voice"],
    ["/sarvam/ineuro/api/v1/iec/start", "POST", "/v1/iec/start"],
  ]) {
    const up = upstream();
    const res = await handle(request(path, { method, body: method === "POST" ? "{}" : undefined }), env(), up);
    assert.equal(res.status, 200, path);
    assert.equal(up.calls[0].input, "https://ineuro-api.dhruvagarwal.in" + want);
    assert.equal(up.calls[0].init.method, method);
    assert.equal(up.calls[0].init.redirect, "manual");
  }
});

test("moving the API is one setting", async () => {
  const up = upstream();
  await handle(request("/sarvam/ineuro/api/v1/settings"), env({ API_ORIGIN: "https://ineuro-api.fly.dev/" }), up);
  assert.equal(up.calls[0].input, "https://ineuro-api.fly.dev/v1/settings");
});

test("/admin and everything not on the list never reach the API", async () => {
  for (const path of [
    "/sarvam/ineuro/api/admin", "/sarvam/ineuro/api/admin/settings", "/sarvam/ineuro/api/admin/visitors/export?addr=1.2.3.4",
    "/sarvam/ineuro/api/v1/../admin/settings", "/sarvam/ineuro/api/v1/%2e%2e/admin/settings", "/sarvam/ineuro/api/v1/..%2fadmin/settings",
    "/sarvam/ineuro/api/v1/%2E%2E%2Fadmin", "/sarvam/ineuro/api//admin/settings", "/sarvam/ineuro/api/v1//admin", "/sarvam/ineuro/api/v1/x%5c..%5cadmin",
    "/sarvam/ineuro/api", "/sarvam/ineuro/api/", "/sarvam/ineuro/api/v1", "/sarvam/ineuro/api/v1/", "/sarvam/ineuro/api/v2/plan", "/sarvam/ineuro/api/healthz/x",
    "/sarvam/ineuro/api/e/x", "/sarvam/ineuro/api/metrics", "/sarvam/ineuro/api/debug/pprof/", "/sarvam/ineuro/api/ADMIN/settings",
  ]) {
    for (const method of ["GET", "POST", "PUT", "DELETE"]) {
      const up = upstream();
      const res = await handle(request(path, { method }), env(), up);
      assert.equal(up.calls.length, 0, `${method} ${path} reached the API`);
      assert.equal(res.status, 404, `${method} ${path}`);
      assert.equal((await res.json()).error.code, "not_found");
    }
  }
});

test("only the methods the API uses are passed on", async () => {
  for (const [path, method] of [["/sarvam/ineuro/api/v1/plan", "DELETE"], ["/sarvam/ineuro/api/v1/plan", "PUT"], ["/sarvam/ineuro/api/v1/plan", "PATCH"], ["/sarvam/ineuro/api/e", "GET"], ["/sarvam/ineuro/api/healthz", "POST"]]) {
    const up = upstream();
    const res = await handle(request(path, { method }), env(), up);
    assert.equal(res.status, 405, `${method} ${path}`);
    assert.ok(res.headers.get("Allow"));
    assert.equal(up.calls.length, 0);
  }
});

test("the API is told who is asking, and the browser cannot say it instead", async () => {
  const up = upstream();
  const req = request(
    "/sarvam/ineuro/api/v1/intake",
    {
      method: "POST",
      body: JSON.stringify({ text: "we make brass lamps" }),
      headers: {
        "Content-Type": "application/json", Cookie: "session=the-main-sites-own; ineuro_vid=v1.abc.def; other=1", "User-Agent": "Mozilla/5.0 (Linux; Android 14)", "Accept-Language": "hi-IN,en;q=0.8",
        DNT: "1", "Sec-GPC": "1", "CF-Connecting-IP": "2405:201:abcd:1234::9",
        // what a visitor might type to pass as someone else or as the Worker
        "X-Proxy-Secret": "guess", "X-Client-IP": "1.2.3.4", "X-Forwarded-For": "1.2.3.4", "X-Geo-Country": "US", "X-Forwarded-Prefix": "/evil", Authorization: "Bearer dev-admin-token",
      },
    },
    { country: "IN", region: "Mahārāshtra", city: "Pune", asn: 55836, asOrganization: "Reliance Jio Infocomm Limited", latitude: "18.5", longitude: "73.8", postalCode: "411001" },
  );
  await handle(req, env(), up);
  const h = up.calls[0].init.headers;
  assert.equal(h.get("X-Proxy-Secret"), "s3cret-s3cret-s3cret-s3cret");
  assert.equal(h.get("X-Client-IP"), "2405:201:abcd:1234::9");
  assert.equal(h.get("X-Forwarded-Prefix"), "/sarvam/ineuro");
  assert.equal(h.get("X-Forwarded-Proto"), "https");
  assert.equal(h.get("X-Geo-Country"), "IN");
  assert.equal(decodeURIComponent(h.get("X-Geo-Region")), "Mahārāshtra");
  assert.equal(h.get("X-Geo-City"), "Pune");
  assert.equal(h.get("X-Geo-ASN"), "55836");
  assert.equal(decodeURIComponent(h.get("X-Geo-Network")), "Reliance Jio Infocomm Limited");
  assert.equal(h.get("Cookie"), "ineuro_vid=v1.abc.def", "only the visitor cookie leaves; the rest of the site's cookies stay");
  assert.equal(h.get("User-Agent"), "Mozilla/5.0 (Linux; Android 14)");
  assert.equal(h.get("Accept-Language"), "hi-IN,en;q=0.8");
  assert.equal(h.get("DNT"), "1");
  assert.equal(h.get("Sec-GPC"), "1");
  assert.equal(h.get("Content-Type"), "application/json");
  for (const never of ["X-Forwarded-For", "Authorization", "X-Geo-Latitude", "X-Geo-Postal-Code"]) assert.equal(h.get(never), null, never);
  const all = [...h.keys()].join(" ");
  assert.doesNotMatch(all, /lat|lon|postal/);
  // the body is passed on as a stream, not read into memory
  assert.ok(up.calls[0].init.body instanceof ReadableStream);
  assert.equal(await new Response(up.calls[0].init.body).text(), '{"text":"we make brass lamps"}');
});

test("the rest of the site's cookies are never sent to the API", async () => {
  assert.equal(visitorCookie("a=1; ineuro_vid=v1.x.y; b=2"), "ineuro_vid=v1.x.y");
  assert.equal(visitorCookie("ineuro_vid_evil=1; xineuro_vid=2; a=ineuro_vid=3"), "");
  assert.equal(visitorCookie(null), "");
  const up = upstream();
  await handle(request("/sarvam/ineuro/api/v1/settings", { headers: { Cookie: "session=abc; theme=dark" } }), env(), up);
  assert.equal(up.calls[0].init.headers.get("Cookie"), null);
});

test("a POST that another website made the browser send is refused; the site's own are not", async () => {
  const post = (headers) => request("/sarvam/ineuro/api/v1/intake", { method: "POST", body: "{}", headers });
  for (const headers of [
    { "Sec-Fetch-Site": "cross-site", Origin: "https://evil.example" },
    { "Sec-Fetch-Site": "cross-site" },
    { "Sec-Fetch-Site": "same-site", Origin: "https://other.dhruvagarwal.in" },
    { Origin: "https://evil.example" }, // an older browser: no Sec-Fetch-Site
    { Origin: "null" },
    { Origin: "http://www.dhruvagarwal.in" },
    { "Sec-Fetch-Site": "cross-site", Origin: SITE }, // Sec-Fetch-Site is the one a page cannot set
  ]) {
    const up = upstream();
    const res = await handle(post(headers), env(), up);
    assert.equal(res.status, 403, JSON.stringify(headers));
    assert.equal((await res.json()).error.code, "cross_site");
    assert.equal(up.calls.length, 0, "it must not reach the API: " + JSON.stringify(headers));
  }
  for (const headers of [{ "Sec-Fetch-Site": "same-origin", Origin: SITE }, { Origin: SITE }, {}]) {
    const up = upstream();
    const res = await handle(post(headers), env(), up);
    assert.equal(res.status, 200, JSON.stringify(headers));
    assert.equal(up.calls.length, 1);
  }
  // analytics is a POST too, and is held to the same rule
  const beacon = await handle(request("/sarvam/ineuro/api/e", { method: "POST", body: "{}", headers: { "Sec-Fetch-Site": "cross-site" } }), env(), upstream());
  assert.equal(beacon.status, 403);
  // following a link from another site to a GET (the "what you hold about me" page) still works
  const up = upstream();
  const link = await handle(request("/sarvam/ineuro/api/v1/privacy/me", { headers: { "Sec-Fetch-Site": "cross-site" } }), env(), up);
  assert.equal(link.status, 200);
});

test("a recording is streamed through with its type", async () => {
  const up = upstream();
  const audio = new Uint8Array(50_000).fill(7);
  await handle(request("/sarvam/ineuro/api/v1/intake/voice", { method: "POST", body: audio, headers: { "Content-Type": "audio/webm" } }), env(), up);
  assert.equal(up.calls[0].init.headers.get("Content-Type"), "audio/webm");
  assert.equal((await new Response(up.calls[0].init.body).arrayBuffer()).byteLength, 50_000);
  const big = await handle(request("/sarvam/ineuro/api/v1/intake/voice", { method: "POST", body: "x", headers: { "Content-Type": "audio/webm", "Content-Length": String(9 * 1024 * 1024) } }), env(), upstream());
  assert.equal(big.status, 413);
});

test("the API's answer comes back as it was sent: status, cookie, body", async () => {
  const refusal = '{"error":{"code":"budget_exhausted","scope":"visitor","message":"…","retry_at":null}}';
  for (const [status, body, type] of [[402, refusal, "application/json"], [429, "too many requests\n", "text/plain; charset=utf-8"], [502, "language service unavailable\n", "text/plain; charset=utf-8"], [204, null, null]]) {
    const up = upstream(() => {
      const h = new Headers({ "Cache-Control": "no-store", "Referrer-Policy": "no-referrer" });
      if (type) h.set("Content-Type", type);
      h.append("Set-Cookie", "ineuro_vid=v1.abc.def; Path=/sarvam/ineuro; Max-Age=7776000; HttpOnly; Secure; SameSite=Lax");
      return new Response(body, { status, headers: h });
    });
    const res = await handle(request("/sarvam/ineuro/api/v1/intake/speak", { method: "POST", body: "{}" }), env(), up);
    assert.equal(res.status, status);
    assert.equal(res.headers.get("Content-Type"), type);
    assert.deepEqual(res.headers.getSetCookie(), ["ineuro_vid=v1.abc.def; Path=/sarvam/ineuro; Max-Age=7776000; HttpOnly; Secure; SameSite=Lax"]);
    assert.equal(res.headers.get("Referrer-Policy"), "no-referrer", "the API's own header is kept");
    assert.equal(res.headers.get("X-Content-Type-Options"), "nosniff");
    if (body) assert.equal(await res.text(), body);
  }
});

test("a clear answer when the laptop is offline", async () => {
  const down = [
    () => { throw new TypeError("fetch failed"); },
    () => new Response("<html>error code: 1033</html>", { status: 530, headers: { "Content-Type": "text/html" } }), // tunnel not running
    () => new Response("<html>Web server is down</html>", { status: 521, headers: { "Content-Type": "text/html" } }),
    () => new Response("<html>Bad gateway</html>", { status: 502, headers: { "Content-Type": "text/html; charset=UTF-8" } }),
    () => new Response("<html>Gateway time-out</html>", { status: 504, headers: { "Content-Type": "text/html" } }),
  ];
  for (const answer of down) {
    const res = await handle(request("/sarvam/ineuro/api/v1/plan", { method: "POST", body: "{}" }), env(), upstream(answer));
    assert.equal(res.status, 502);
    assert.equal(res.headers.get("Content-Type"), "application/json");
    const body = await res.json();
    assert.equal(body.error.code, "api_offline");
    assert.match(body.error.message, /not running right now/);
  }
});

test("without its secret or its API address the Worker passes nothing on", async () => {
  for (const broken of [{ PROXY_SECRET: undefined }, { PROXY_SECRET: "" }, { API_ORIGIN: undefined }, { API_ORIGIN: "not a url" }, { API_ORIGIN: "http://ineuro-api.dhruvagarwal.in" }, { API_ORIGIN: "http://127.0.0.1.example.org" }, { API_ORIGIN: "ftp://localhost" }]) {
    const up = upstream();
    const res = await handle(request("/sarvam/ineuro/api/v1/settings"), env(broken), up);
    assert.equal(res.status, 500);
    assert.equal((await res.json()).error.code, "worker_misconfigured");
    assert.equal(up.calls.length, 0);
  }
});

test("plain http is accepted only for an API on this computer, for a rehearsal with wrangler dev", async () => {
  for (const origin of ["http://127.0.0.1:8091", "http://localhost:8091"]) {
    const up = upstream();
    const res = await handle(request("/sarvam/ineuro/api/v1/settings"), env({ API_ORIGIN: origin }), up);
    assert.equal(res.status, 200);
    assert.equal(up.calls[0].input, origin + "/v1/settings");
  }
});

test("apiRequest sends no body with GET", () => {
  const { init } = apiRequest(request("/sarvam/ineuro/api/v1/settings"), "https://x/v1/settings", env());
  assert.equal(init.body, undefined);
  assert.equal(init.headers.get("X-Client-IP"), null); // no address known: none invented
});
