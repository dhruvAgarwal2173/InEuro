// Sums the gzip size of every JS file referenced by the built landing page
// and fails above the budget. Run after `next build`.
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { gzipSync } from "node:zlib";

const BUDGET_KB = 100;
const out = join(process.cwd(), "out");
const page = join(out, "en", "index.html");
if (!existsSync(page)) {
  console.error("out/en/index.html not found. Run `bun run build` first.");
  process.exit(2);
}
const html = readFileSync(page, "utf8");
// A site built under a base path names its files with it ("/sarvam/ineuro/_next/..."); on disk they sit at the top of out/.
const basePath = (process.env.NEXT_PUBLIC_BASE_PATH || "").replace(/\/+$/, "");
const onDisk = (p) => (basePath && p.startsWith(basePath + "/") ? p.slice(basePath.length) : p);
const files = new Set();
// <script src>, <link rel=preload/modulepreload href>, and chunk paths named in inline scripts
for (const m of html.matchAll(/["'(\\]((?:\/|static\/)[^"'()\\\s<>]*?\.js)(?:\?[^"'\\\s<>]*)?["'\\)]/g)) {
  let p = m[1];
  if (!p.startsWith("/")) p = "/_next/" + p;
  files.add(onDisk(decodeURI(p)));
}

// Scripts marked nomodule are legacy polyfills: browsers that support ES modules
// (every browser this app targets) never download them, so they are listed
// separately and not counted towards the first-load total.
const legacy = new Set();
for (const m of html.matchAll(/<script\b[^>]*\bnomodule\b[^>]*>/gi)) {
  const src = /src="([^"?]+)/.exec(m[0]);
  if (src) legacy.add(onDisk(decodeURI(src[1])));
}

let total = 0;
let legacyTotal = 0;
const rows = [];
for (const f of files) {
  const path = join(out, f);
  if (!existsSync(path)) continue;
  const gz = gzipSync(readFileSync(path), { level: 9 }).length;
  if (legacy.has(f)) {
    legacyTotal += gz;
    rows.push([gz, f + "  (nomodule polyfill, old browsers only, not counted)"]);
  } else {
    total += gz;
    rows.push([gz, f]);
  }
}
rows.sort((a, b) => b[0] - a[0]);
for (const [gz, f] of rows) console.log(`${(gz / 1024).toFixed(1).padStart(7)} KB  ${f}`);
const kb = total / 1024;
const inlineKb = gzipSync(html).length / 1024;
console.log(`${kb.toFixed(1).padStart(7)} KB  total gzip JS on first load of /en/ (budget ${BUDGET_KB} KB)`);
if (legacyTotal) console.log(`${((total + legacyTotal) / 1024).toFixed(1).padStart(7)} KB  total including nomodule polyfills`);
console.log(`${inlineKb.toFixed(1).padStart(7)} KB  the HTML document itself, gzip (not counted)`);
if (rows.length === 0) {
  console.error("No JS files found: the script could not read the build output.");
  process.exit(2);
}
if (kb > BUDGET_KB) {
  console.error(`FAIL: ${(kb - BUDGET_KB).toFixed(1)} KB over budget.`);
  process.exit(1);
}
console.log("PASS");
