import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { migrate } from "./profile";
import { GROUPS, STEP_GROUP, groupOfLicence, groupOfStep } from "./readiness";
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
