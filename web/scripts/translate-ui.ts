// Writes the site's fixed text in each Indian language: dictionaries/<code>.json.
// Run from the project root with `make translate`. Needs SARVAM_API_KEY in the environment.
//
// Every translation is kept in dictionaries/translations.json, keyed by the English sentence,
// so a run only translates sentences that are new or changed. To correct a translation,
// edit it in that file and run again: a stored translation is never overwritten.
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import en from "../dictionaries/en";
import { glossary } from "../lib/glossary";

// The languages the site is offered in besides English.
export const TARGETS = (process.env.ONLY ? process.env.ONLY.split(",") : ["hi", "bn", "ta", "te", "kn", "ml", "mr", "gu", "pa", "od", "as"]);
const KEEP = new Set(["locale", "appName"]); // never translated

const key = process.env.SARVAM_API_KEY;
if (!key && process.env.CONFIRM === "yes") {
  console.error("SARVAM_API_KEY is not set. Add it to .env and run again.");
  process.exit(1);
}
const dir = join(process.cwd(), "dictionaries"); // run from web/, as `make translate` does
const storePath = join(dir, "translations.json");
const store: Record<string, Record<string, string>> = existsSync(storePath) ? JSON.parse(readFileSync(storePath, "utf8")) : {};

async function translate(text: string, target: string): Promise<string> {
  for (let attempt = 0; ; attempt++) {
    const res = await fetch("https://api.sarvam.ai/translate", {
      method: "POST",
      headers: { "content-type": "application/json", "api-subscription-key": key! },
      body: JSON.stringify({ input: text, source_language_code: "en-IN", target_language_code: `${target}-IN`, model: "sarvam-translate:v1" }),
    });
    if (res.ok) return ((await res.json()) as { translated_text: string }).translated_text.trim();
    if (attempt >= 8 || (res.status !== 429 && res.status < 500)) throw new Error(`translate failed with status ${res.status}: ${(await res.text()).slice(0, 300)}`);
    await new Promise((r) => setTimeout(r, res.status === 429 ? 20000 : 3000));
  }
}

// A translation is used only if it kept every {placeholder} of the English.
// Placeholders are sent as a neutral token, since the service translates words inside braces.
const holders = (s: string) => s.match(/\{[a-z]+\}/g) ?? [];
const hide = (s: string) => holders(s).reduce((t, h, i) => t.replace(h, `XQ${i + 1}Z`), s);
const show = (src: string, out: string) => holders(src).reduce((t, h, i) => t.replace(`XQ${i + 1}Z`, h), out);
const kept = (src: string, out: string) => holders(src).every((m) => out.includes(m));

const glossaryText = Object.fromEntries(glossary.map((g) => [g.id, { name: g.name, what: g.what, get: g.get, links: g.links.map((l) => l.label) }]));
const source = { ...en, glossary: glossaryText };

function strings(node: unknown, out: Set<string>, k = "") {
  if (KEEP.has(k)) return;
  if (typeof node === "string") node.trim() && out.add(node);
  else if (node && typeof node === "object") for (const [kk, v] of Object.entries(node)) strings(v, out, kk);
}
function build(node: unknown, map: Record<string, string>, k = ""): unknown {
  if (typeof node === "string") return KEEP.has(k) ? node : (map[node] ?? node);
  if (Array.isArray(node)) return node.map((v) => build(v, map));
  if (node && typeof node === "object") return Object.fromEntries(Object.entries(node).map(([kk, v]) => [kk, build(v, map, kk)]));
  return node;
}

const all = new Set<string>();
strings(source, all);

// The translation service charges for every character sent, so the default is to report what
// would be sent and stop. Run with CONFIRM=yes to send it.
if (process.env.CONFIRM !== "yes") {
  let chars = 0;
  for (const target of TARGETS) {
    const todo = [...all].filter((s) => !(s in (store[target] ?? {})));
    const n = todo.reduce((sum, s) => sum + s.length, 0);
    chars += n;
    console.log(`${target}: would send ${todo.length} sentences, ${n} characters`);
  }
  if (chars > 0) {
    console.log(`Total ${chars} characters. Nothing was sent. Check that against your translation price, then run again with CONFIRM=yes.`);
    process.exit(0);
  }
  // Every sentence already has a stored translation (for example, added to translations.json by hand):
  // nothing needs sending, so the language files are simply written again below.
}
for (const target of TARGETS) {
  const map = (store[target] ??= {});
  const todo = [...all].filter((s) => !(s in map));
  let rejected = 0;
  // Several sentences go in one request, one per line, to stay inside the service's rate limit.
  // If the lines do not come back one for one, that batch is sent sentence by sentence.
  const batches: string[][] = [];
  for (const s of todo) {
    const last = batches[batches.length - 1];
    if (last && !s.includes("\n") && last.length < 12 && last.join("\n").length + s.length < 900 && !last[0].includes("\n")) last.push(s);
    else batches.push([s]);
  }
  const accept = (s: string, out: string) => {
    if (out && kept(s, out)) map[s] = out;
    else rejected++;
  };
  for (const batch of batches) {
    const lines = batch.length > 1 ? (await translate(batch.map(hide).join("\n"), target)).split("\n").map((l) => l.trim()).filter(Boolean) : [];
    if (lines.length === batch.length) batch.forEach((s, i) => accept(s, show(s, lines[i])));
    else for (const s of batch) accept(s, show(s, await translate(hide(s), target)));
    writeFileSync(storePath, JSON.stringify(store, null, 1) + "\n");
  }
  writeFileSync(storePath, JSON.stringify(store, null, 1) + "\n");
  const dict = build(source, map) as Record<string, unknown>;
  dict.locale = `${target === "od" ? "or" : target}-IN`;
  writeFileSync(join(dir, `${target}.json`), JSON.stringify(dict, null, 1) + "\n");
  console.log(`${target}: ${todo.length} translated now, ${rejected} kept in English (lost a placeholder or name), ${all.size} sentences in all`);
}
