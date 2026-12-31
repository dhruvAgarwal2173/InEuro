import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { migrate } from "./profile";
import { GROUPS, STEP_GROUP, calm, groupOfLicence, groupOfStep, plainProducts } from "./readiness";
import { progress, ticked, transition, type Flow } from "./flow";
import { cleanPlan, summary } from "./planApi";

test("every published step has its part of the list", () => {
  const { actions } = JSON.parse(readFileSync(join(import.meta.dir, "..", "public", "catalog", "en", "actions.json"), "utf8")) as { actions: { id: string }[] };
  expect(actions.length).toBeGreaterThan(0);
  expect(actions.filter((a) => !STEP_GROUP[a.id]).map((a) => a.id)).toEqual([]);
  for (const g of Object.values(STEP_GROUP)) expect(GROUPS).toContain(g);
  expect(groupOfStep("a-step-from-tomorrow")).toBe("business");
});

test("licences: by what asks for them, and the per-consignment certificate with each shipment", () => {
  expect(groupOfLicence("fssai", "law")).toBe("product");
  expect(groupOfLicence("some-scheme-code", "benefits")).toBe("product");
  expect(groupOfLicence("a-buyer-ask", "buyer")).toBe("europe");
  expect(groupOfLicence("phytosanitary", "buyer")).toBe("shipment");
});

test("licence ticks kept under the old key become ordinary ticks", () => {
  const p = migrate({ v: 2, products: [], done: { "iec-apply": "2026-12-29" }, held: { fssai: "2026-12-30", "BAD ID": "2026-12-30", eic: "soon" } });
  expect(p.done).toEqual({ "iec-apply": "2026-12-29", fssai: "2026-12-30" });
  expect("held" in p).toBe(false);
});

test("a plan's licences are saved with it, can be ticked, counted and shared; a rule that only changes often cannot", () => {
  const plan = cleanPlan({ as_of: "2026-12-31", actions: [{ id: "dgft-account" }], products: [{ hs6: "100630", name: "Rice" }], licences: [{ id: "fssai", need: "law", hs6: ["100630"] }, { id: "rice-rule", need: "policy", hs6: ["100630"] }] })!;
  const s = summary(plan);
  expect(s.needs).toEqual(["fssai"]);
  const saved = migrate({ v: 2, stage: "not_exporting", state: "TN", products: [{ name: "Rice", hs6: "100630" }], done: {}, plan: { asOf: s.asOf, actions: s.actions, needs: s.needs } });
  expect(saved.plan?.needs).toEqual(["fssai"]);
  const ready = { at: "plan_ready", ctx: { saved, shared: false } } as unknown as Flow;
  const after = transition(ready, { type: "TICK", id: "fssai", done: true, on: "2026-12-31" });
  expect(after.ctx.saved.done).toEqual({ fssai: "2026-12-31" });
  expect(transition(ready, { type: "TICK", id: "rice-rule", done: true, on: "2026-12-31" })).toBe(ready);
  expect(progress(after.ctx.saved)).toEqual({ done: 1, total: 2 });
  expect(ticked(after.ctx.saved)).toEqual(["fssai"]);
});

// the page must never say "no licence of its own" for a product something is known about
const pos = (hs6: string, status: "" | "free" | "free_with_conditions" | "restricted" | "prohibited" | "varies", pending = 0) =>
  cleanPlan({
    as_of: "2026-12-31",
    export: [
      {
        hs6,
        status,
        facts: status || !pending ? [{ kind: "notice", scope: "all", status: status === "varies" || status === "" ? "other" : status, says: "What the notice decided.", date: "2026-04-06", number: "04/2026-27", title: "Amendment", url: "https://content.dgft.gov.in/a.pdf" }] : [],
        pending: Array.from({ length: pending }, (_, i) => ({ kind: "notice", scope: "all", date: "2026-12-20", number: String(i), title: "Amendment in export policy", url: "https://content.dgft.gov.in/b.pdf" })),
      },
    ],
  })!.export!;
const all = () => true;

test("a product with any position is never called a product with nothing to get", () => {
  for (const status of ["restricted", "prohibited", "free_with_conditions", "varies", "free", ""] as const) expect(plainProducts(["440131"], [], pos("440131", status), all)).toEqual([]);
  expect(plainProducts(["440131"], [], pos("440131", "", 1), all)).toEqual([]); // only a notice nobody has read
  expect(plainProducts(["440131", "610910"], [], pos("440131", "restricted"), all)).toEqual(["610910"]);
  expect(plainProducts(["610910"], [], [], all)).toEqual(["610910"]);
});

test("nothing is called plain when a licence covers it, the build cannot word a licence, or the API is silent", () => {
  const fssai = { id: "fssai", need: "law" as const, hs6: ["090411"], some: [] };
  expect(plainProducts(["090411", "610910"], [fssai], [], all)).toEqual(["610910"]);
  expect(plainProducts(["090411"], [{ ...fssai, need: "benefits" }], [], all)).toEqual(["090411"]);
  expect(plainProducts(["610910"], [fssai], [], () => false)).toEqual([]);
  expect(plainProducts(["610910"], null, [], all)).toEqual([]);
  expect(plainProducts(["610910"], [], null, all)).toEqual([]); // an API that sends no positions
});

test("the box is a warning unless everything known leaves the export open", () => {
  expect(calm(pos("110100", "free"))).toBe(true);
  expect(calm(pos("121190", ""))).toBe(true); // a change that is not about permission
  for (const status of ["restricted", "prohibited", "free_with_conditions", "varies"] as const) expect(calm(pos("440131", status))).toBe(false);
  expect(calm(pos("110100", "free", 1))).toBe(false); // something newer has not been read
  expect(calm([...pos("110100", "free"), ...pos("440131", "restricted")])).toBe(false);
});

test("a position is cleaned: a status must rest on a read fact, and a fact must be readable at its source", () => {
  const raw = (over: object) => cleanPlan({ as_of: "2026-12-31", export: [{ hs6: "440131", status: "restricted", facts: [], pending: [], ...over }] })!.export!;
  expect(raw({})).toEqual([]); // nothing in it
  expect(raw({ facts: [{ kind: "notice", scope: "all", status: "restricted", says: "Needs a licence.", date: "2026-04-06", number: "4", url: "http://insecure.example/a.pdf" }] })).toEqual([]);
  expect(raw({ facts: [{ kind: "notice", scope: "all", status: "banned", says: "Needs a licence.", date: "2026-04-06", number: "4", url: "https://content.dgft.gov.in/a.pdf" }] })).toEqual([]); // unknown status: not a read fact
  const ok = raw({ facts: [{ kind: "rule", scope: "some", goods: ["Red Sanders"], status: "restricted", says: "Needs DGFT permission.", date: "2026-12-31", licence_id: "red-sanders-rule" }], status: "varies" });
  expect(ok).toHaveLength(1);
  expect(ok[0].status).toBe("varies");
  expect(ok[0].facts[0]).toMatchObject({ kind: "rule", scope: "some", goods: ["Red Sanders"], licence: "red-sanders-rule", status: "restricted" });
  expect(cleanPlan({ as_of: "2026-12-31" })!.export).toBeNull(); // an older API
});
