import { describe, expect, test } from "bun:test";
import { MARK_SAVED_PLAN } from "./mark";
import { BASE, KEYS, base, inLanguage, inside, stored, storedJs, trimBase } from "./paths";
import { migrate, type ProfileV2 } from "./profile";
import { clientFields } from "./track";

const PUBLIC = "/sarvam/ineuro"; // what deploy/build-site.sh builds with

/** A stand-in for localStorage. */
function store(start: Record<string, string> = {}) {
  const data = new Map(Object.entries(start));
  return { data, getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) };
}

describe("the base path", () => {
  test("is empty unless the build sets it", () => {
    expect(BASE).toBe(""); // the tests run as local development does
    expect(trimBase(undefined)).toBe("");
    expect(trimBase("")).toBe("");
    expect(trimBase("/")).toBe("");
    expect(trimBase("/sarvam/ineuro")).toBe(PUBLIC);
    expect(trimBase("/sarvam/ineuro/")).toBe(PUBLIC);
  });

  test("base(): without a prefix every address is what it was", () => {
    expect(base("/en/")).toBe("/en/");
    expect(base("/catalog/deals/eu-tariff.json")).toBe("/catalog/deals/eu-tariff.json");
    expect(base("/en/plan/?code=610910&stage=exporting", "")).toBe("/en/plan/?code=610910&stage=exporting");
  });

  test("base(): with a prefix", () => {
    expect(base("/", PUBLIC)).toBe("/sarvam/ineuro/");
    expect(base("/en/", PUBLIC)).toBe("/sarvam/ineuro/en/");
    expect(base("/catalog/lookups/rodtep-4r.json", PUBLIC)).toBe("/sarvam/ineuro/catalog/lookups/rodtep-4r.json");
    expect(base("/hi/plan/?code=610910&stage=exporting&state=TN", PUBLIC)).toBe("/sarvam/ineuro/hi/plan/?code=610910&stage=exporting&state=TN");
  });

  test("inside(): the browser's path as a path of this site", () => {
    expect(inside("/en/plan/")).toBe("/en/plan/");
    expect(inside("/en/plan/", "")).toBe("/en/plan/");
    expect(inside("/sarvam/ineuro/en/plan/", PUBLIC)).toBe("/en/plan/");
    expect(inside("/sarvam/ineuro/", PUBLIC)).toBe("/");
    expect(inside("/sarvam/ineuro", PUBLIC)).toBe("/");
    // not ours: another page of the address the site shares
    expect(inside("/sarvam/ineuro-other/en/", PUBLIC)).toBe("/sarvam/ineuro-other/en/");
    expect(inside("/about/", PUBLIC)).toBe("/about/");
  });

  test("inside() undoes base()", () => {
    for (const at of ["", PUBLIC]) for (const p of ["/", "/en/", "/ta/schemes/rodtep/list/"]) expect(inside(base(p, at), at)).toBe(p);
  });
});

describe("the language switch", () => {
  test("the same page in another language", () => {
    expect(inLanguage("/en/", "en", "hi")).toBe("/hi/");
    expect(inLanguage("/en/schemes/rodtep/list/", "en", "ta")).toBe("/ta/schemes/rodtep/list/");
    expect(inLanguage("/hi/plan/", "hi", "en")).toBe("/en/plan/");
    expect(inLanguage("/en/deals/eu/gains/", "en", "en")).toBe("/en/deals/eu/gains/");
    expect(inLanguage(null, "bn", "en")).toBe("/en/"); // no path known yet: that language's home
  });

  test("the plain link, without and with a prefix", () => {
    // the router is given the bare path (Next.js adds the base path itself); the <a href> gets it by hand
    expect(base(inLanguage("/en/schemes/", "en", "hi"), "")).toBe("/hi/schemes/");
    expect(base(inLanguage("/en/schemes/", "en", "hi"), PUBLIC)).toBe("/sarvam/ineuro/hi/schemes/");
    expect(base(inLanguage("/en/", "en", "mr"), PUBLIC)).toBe("/sarvam/ineuro/mr/");
  });

  test("a language code is never taken from the base path", () => {
    // Next.js gives the path without the base path, so the first part is always the language
    expect(inLanguage(inside("/sarvam/ineuro/en/start/", PUBLIC), "en", "gu")).toBe("/gu/start/");
  });
});

describe("what is kept on the device", () => {
  const saved: ProfileV2 = { v: 2, stage: "not_exporting", state: "TN", products: [{ name: "T-shirts of cotton", hs6: "610910", code: "61091000" }], iec: "none", done: { "dgft-account": "2026-12-29" }, plan: { asOf: "2026-12-28", actions: ["dgft-account", "iec-apply"] } };

  test("every key carries the site's own prefix", () => {
    for (const key of Object.values(KEYS)) expect(key.startsWith("ineuro:")).toBe(true);
    expect(new Set(Object.values(KEYS)).size).toBe(Object.keys(KEYS).length);
  });

  test("a plan saved under the old name is brought over once, unchanged", () => {
    const raw = JSON.stringify(saved);
    const s = store({ profile: raw, lang: "hi" });
    expect(stored("profile", s, "")).toBe(raw);
    expect(s.data.get(KEYS.profile)).toBe(raw);
    expect(migrate(JSON.parse(s.data.get(KEYS.profile)!))).toEqual(saved); // profile v2, every field
    expect(s.data.get("profile")).toBe(raw); // the old one is left where it was
    expect(stored("lang", s, "")).toBe("hi");
    expect(s.data.get(KEYS.lang)).toBe("hi");
  });

  test("the new name wins once it exists", () => {
    const s = store({ profile: JSON.stringify(saved), [KEYS.profile]: '{"v":2,"products":[],"done":{}}' }); // "Start again" after the move
    expect(stored("profile", s, "")).toBe('{"v":2,"products":[],"done":{}}');
    expect(store().getItem(KEYS.profile)).toBeNull();
    expect(stored("profile", store(), "")).toBeNull();
  });

  test("under a base path a plain name belongs to the other site and is never read or copied", () => {
    const s = store({ profile: '{"theme":"dark"}', lang: "fr" });
    expect(stored("profile", s, PUBLIC)).toBeNull();
    expect(stored("lang", s, PUBLIC)).toBeNull();
    expect([...s.data.keys()]).toEqual(["profile", "lang"]);
    s.setItem(KEYS.lang, "ta");
    expect(stored("lang", s, PUBLIC)).toBe("ta");
  });

  test("the inline scripts read the same keys", () => {
    expect(storedJs("profile", PUBLIC)).toBe('localStorage.getItem("ineuro:profile")');
    expect(storedJs("lang", PUBLIC)).not.toContain('"lang"');
    expect(MARK_SAVED_PLAN).toContain('"ineuro:profile"');
    // the script behaves as stored() does
    const run = (name: "lang" | "profile", s: ReturnType<typeof store>, at: string) => new Function("localStorage", `return ${storedJs(name, at)}`)(s) as string | null;
    const local = store({ profile: JSON.stringify(saved) });
    expect(run("profile", local, "")).toBe(JSON.stringify(saved));
    expect(local.data.get(KEYS.profile)).toBe(JSON.stringify(saved));
    const shared = store({ lang: "fr" });
    expect(run("lang", shared, PUBLIC)).toBeNull();
    expect([...shared.data.keys()]).toEqual(["lang"]);
  });
});

describe("what the tracker says about the device", () => {
  test("the six fields of the API contract, and nothing else", () => {
    expect(clientFields({ screenW: 412, screenH: 915, viewportW: 412, viewportH: 780, memory: 4, tz: "Asia/Kolkata" })).toEqual({
      screen_w: 412, screen_h: 915, viewport_w: 412, viewport_h: 780, memory_gb: 4, tz: "Asia/Kolkata",
    });
  });
  test("what the browser does not give is left out", () => {
    expect(clientFields({ screenW: 1280, screenH: 720, viewportW: 1263.5, viewportH: 0 })).toEqual({ screen_w: 1280, screen_h: 720, viewport_w: 1264 });
    expect(clientFields({ memory: 0, tz: "not a zone!" })).toEqual({});
    expect(clientFields({})).toEqual({});
  });
});
