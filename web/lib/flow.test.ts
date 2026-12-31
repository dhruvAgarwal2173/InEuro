import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  COMMON_STATES, GUARDS, STATES, TRANSITIONS, asks, complete, effect, hasSubject, initial, parseQuery, planRequest, prepares, progress,
  parseDone, readIntake, readSpent, safeName, savedRequest, shareQuery, spentScope, ticked, transition,
  type Draft, type Event, type Flow, type IntakeFacts, type IntakeResponse, type Query,
} from "./flow";
import { cleanPlan, summary } from "./planApi";
import { EMPTY, migrate, type Saved } from "./profile";

const none: Saved = { products: [], done: {} };
const tshirt = { name: "T-shirts of cotton", hs6: "610910" };
const shrimp = { name: "Frozen shrimps", hs6: "030617" };
const mine: Saved = { stage: "not_exporting", state: "TN", products: [tshirt], done: { "dgft-account": "2026-12-29" }, plan: { asOf: "2026-12-28", actions: ["dgft-account", "iec-apply", "eu-deal-read"] } };
const hold: Saved = { stage: "no_business", products: [], done: {} };
const planOk: Event = { type: "PLAN_OK", plan: { asOf: "2026-12-28", actions: ["dgft-account", "iec-apply", "eu-deal-read"], names: { "610910": "T-shirts, singlets and other vests; of cotton, knitted or crocheted" } } };

const run = (events: Event[], from: Flow = initial) => events.reduce(transition, from);
const init = (page: "home" | "plan", saved: Saved = none, query: Query = {}): Event => ({ type: "INIT", page, lang: "en", saved, query, on: "2026-12-31" });
const home = (saved: Saved = none, query: Query = {}) => run([init("home", saved, query)]);
const plan = (saved: Saved = none, query: Query = {}) => run([init("plan", saved, query)]);
const facts = (over: Partial<IntakeFacts> = {}): IntakeFacts => ({ isBusiness: true, products: [tshirt], pending: [], ...over });
const towels: IntakeFacts["pending"] = [
  { name: "towels", choices: [{ hs6: "630260", label: "Toilet and kitchen linen of terry", under: "Bed linen" }, { hs6: "630491", code: "63049190", label: "Other", under: "Furnishing articles" }] },
];
const sending = (saved: Saved = none) => run([{ type: "SEND", text: "I make towels" }], home(saved));
const rowOf = (from: Flow, event: Event) => TRANSITIONS.find((r) => r.from === from.at && r.on === event.type && r.guard.split(" & ").every((g) => GUARDS[g as keyof typeof GUARDS](from.ctx, event)))?.id;

describe("the table in docs/FLOW.md", () => {
  test("equals TRANSITIONS", () => {
    const doc = readFileSync(join(import.meta.dir, "..", "..", "docs", "FLOW.md"), "utf8");
    const body = doc.slice(doc.indexOf("<!-- transitions:start -->"), doc.indexOf("<!-- transitions:end -->"));
    const rows = body
      .split("\n")
      .filter((l) => /^\|\s*\d+\s*\|/.test(l))
      .map((l) => l.replace(/`/g, "").split("|").slice(1, 6).map((c) => c.trim()));
    expect(rows.length).toBe(65);
    expect(rows).toEqual(TRANSITIONS.map((r) => [String(r.id), r.from, r.on, r.guard, r.to]));
  });

  test("the diagram has one edge for every row, and no other", () => {
    const doc = readFileSync(join(import.meta.dir, "..", "..", "docs", "FLOW.md"), "utf8");
    const start = doc.indexOf("```mermaid");
    const edges = doc
      .slice(start, doc.indexOf("```", start + 3))
      .split("\n")
      .map((l) => l.trim().replace(/ \((too short|refreshed)\)$/, ""))
      .filter((l) => l.includes("-->") && !l.includes("[*]"));
    const rows = TRANSITIONS.map((r) => `${r.from} --> ${r.to}: ${r.on}${r.guard === "always" ? "" : ` [${r.guard}]`}`);
    expect(edges.filter((e) => !rows.includes(e))).toEqual([]);
    expect(rows.filter((r) => !edges.includes(r))).toEqual([]);
    expect(edges.length).toBe(rows.length);
  });

  test("every guard named in a row exists", () => {
    for (const r of TRANSITIONS) for (const g of r.guard.split(" & ")) expect(typeof GUARDS[g as keyof typeof GUARDS]).toBe("function");
  });
});

describe("every row fires", () => {
  const asking = run([{ type: "PICK", product: tshirt }], home());
  const unclear = run([{ type: "INTAKE_OK", facts: facts({ products: [], pending: towels }) }], sending());
  const full = run([{ type: "INTAKE_OK", facts: facts({ state: "TN", exports: false }) }], sending(mine)); // a plan is saved, so the answers are shown first
  const loading = plan(mine);
  const ready = run([planOk], loading);
  const failed = run([{ type: "PLAN_FAIL", reason: "down" }], loading);
  const sharedLoading = plan(mine, { code: "030617", stage: "exporting", state: "AP" });
  const sharedReady = run([planOk], sharedLoading);
  const sharedFailed = run([{ type: "PLAN_FAIL", reason: "down" }], sharedLoading);
  const sharedHold = plan(mine, { stage: "no_business" });
  const tick: Event = { type: "TICK", id: "iec-apply", done: true, on: "2026-12-29" };

  const cases: [number, Flow, Event][] = [
    [1, initial, init("home", mine, { change: "1" })],
    [2, initial, init("home")],
    [3, initial, init("plan")],
    [4, initial, init("plan", hold)],
    [5, initial, init("plan", mine)],
    [6, home(), { type: "PICK", product: tshirt }],
    [7, home(), { type: "SEND", text: "I make towels" }],
    [8, home(), { type: "SEND", text: " a " }],
    [9, home(), { type: "NO_BUSINESS" }],
    [10, home(mine), { type: "CONTINUE" }],
    [11, home(mine), { type: "START_AGAIN" }],
    [12, sending(), { type: "INTAKE_OK", facts: facts({ isBusiness: false, products: [] }) }],
    [13, sending(), { type: "INTAKE_OK", facts: facts({ products: [] }) }],
    [14, sending(), { type: "INTAKE_OK", facts: facts() }],
    [15, sending(), { type: "INTAKE_FAIL" }],
    [16, unclear, { type: "CHOOSE", choice: null }],
    [17, run([{ type: "SKIP_STATE" }, { type: "SET_EXPORTS", exports: true }], unclear), { type: "CHOOSE", choice: 0 }],
    [18, unclear, { type: "CHOOSE", choice: 1 }],
    [19, run([{ type: "SET_EXPORTS", exports: false }], asking), { type: "SET_STATE", state: "TN" }],
    [20, asking, { type: "SET_STATE", state: "TN" }],
    [21, run([{ type: "SET_EXPORTS", exports: false }], asking), { type: "SKIP_STATE" }],
    [22, asking, { type: "SKIP_STATE" }],
    [23, run([{ type: "SKIP_STATE" }], asking), { type: "SET_EXPORTS", exports: true }],
    [24, asking, { type: "SET_EXPORTS", exports: true }],
    [25, full, { type: "GO" }],
    [26, asking, { type: "BACK" }],
    [27, loading, planOk],
    [28, loading, { type: "PLAN_FAIL", reason: "bad" }],
    [29, loading, { type: "PLAN_FAIL", reason: "down" }],
    [30, failed, { type: "RETRY" }],
    [31, ready, tick],
    [32, failed, tick],
    [33, sharedReady, { type: "ADOPT", on: "2026-12-31" }],
    [34, sharedHold, { type: "ADOPT", on: "2026-12-31" }],
    [35, sharedFailed, { type: "ADOPT", on: "2026-12-31" }],
    [63, ready, planOk],
  ];

  // rows 36 to 62 are the microphone and the two new ways out of `sending`: voice.test.ts fires each of them
  test("the cases cover rows 1 to 35 and 63", () => {
    expect(cases.map((c) => c[0])).toEqual(TRANSITIONS.filter((r) => r.id <= 35 || r.id === 63).map((r) => r.id));
  });
  for (const [id, from, event] of cases) {
    const rule = TRANSITIONS.find((r) => r.id === id)!;
    test(`row ${id}: ${rule.from} + ${rule.on} [${rule.guard}] -> ${rule.to}`, () => {
      expect(from.at).toBe(rule.from);
      expect(rowOf(from, event)).toBe(id);
      expect(transition(from, event).at).toBe(rule.to);
    });
  }

  test("an event with no row returns the same object", () => {
    const all: Event[] = [init("home"), { type: "GO" }, { type: "CONTINUE" }, { type: "START_AGAIN" }, { type: "ADOPT", on: "2026-12-31" }, tick, { type: "RETRY" }, planOk, { type: "INTAKE_FAIL" }, { type: "SET_STATE", state: "XX" }, { type: "CHOOSE", choice: 0 }];
    const start = home();
    for (const e of all) expect(transition(start, e)).toBe(start);
    expect(transition(initial, { type: "PICK", product: tshirt })).toBe(initial);
    expect(transition(asking, { type: "GO" })).toBe(asking); // not complete yet
    expect(transition(asking, { type: "SET_STATE", state: "XX" })).toBe(asking);
    expect(transition(asking, { type: "CHOOSE", choice: 0 })).toBe(asking); // nothing pending
    expect(transition(unclear, { type: "CHOOSE", choice: 7 })).toBe(unclear);
    expect(transition(ready, { type: "ADOPT", on: "2026-12-31" })).toBe(ready); // an own plan
    const gone = run([{ type: "SKIP_STATE" }, { type: "SET_EXPORTS", exports: true }], asking);
    expect(gone.at).toBe("to_plan");
    for (const e of [...all, { type: "BACK" } as Event, { type: "SKIP_STATE" } as Event]) expect(transition(gone, e)).toBe(gone);
    const empty = plan();
    for (const e of all) expect(transition(empty, e)).toBe(empty);
  });

  test("the machine never changes the object it was given", () => {
    const before = JSON.stringify(ready);
    transition(ready, tick);
    transition(ready, { type: "TICK", id: "dgft-account", done: false, on: "" });
    expect(JSON.stringify(ready)).toBe(before);
  });
});

describe("home: the typed path", () => {
  test("pick, then two taps, opens the plan and saves it", () => {
    const asking = run([{ type: "PICK", product: tshirt }], home());
    expect(asking.at).toBe("asking");
    expect(asks(asking.ctx)).toBe("state"); // one question at a time
    const one = transition(asking, { type: "SET_EXPORTS", exports: false });
    expect(one.at).toBe("asking");
    expect(one.ctx.saved).toBe(asking.ctx.saved); // nothing is saved before the last answer
    const done = transition(one, { type: "SET_STATE", state: "TN" });
    expect(done.at).toBe("to_plan");
    expect(done.ctx.saved).toEqual({ stage: "not_exporting", state: "TN", products: [tshirt], done: {} });
    expect(effect(done)).toEqual({ type: "goto", path: "plan/" });
    expect(shareQuery(done.ctx.draft)).toBe("code=610910&stage=not_exporting&state=TN");
  });

  test("the state first, then the export answer: the order the page asks in", () => {
    const one = run([{ type: "PICK", product: tshirt }, { type: "SET_STATE", state: "TN" }], home());
    expect([one.at, asks(one.ctx)]).toEqual(["asking", "exports"]);
    expect(transition(one, { type: "SET_EXPORTS", exports: false }).at).toBe("to_plan");
  });

  test("the same with Skip", () => {
    const done = run([{ type: "PICK", product: tshirt }, { type: "SET_EXPORTS", exports: true }, { type: "SKIP_STATE" }], home());
    expect(done.at).toBe("to_plan");
    expect(done.ctx.saved.stage).toBe("exporting");
    expect(done.ctx.saved.state).toBeUndefined();
    expect(effect(done)).toEqual({ type: "goto", path: "plan/" });
    expect(shareQuery(done.ctx.draft)).toBe("code=610910&stage=exporting");
  });

  test("Change on the strip goes back to the box and keeps the answers given", () => {
    const back = run([{ type: "PICK", product: tshirt }, { type: "SET_STATE", state: "GJ" }, { type: "BACK" }], home());
    expect(back.at).toBe("start");
    expect(back.ctx.draft.products).toEqual([]);
    expect(back.ctx.draft.state).toBe("GJ");
    expect(run([{ type: "PICK", product: shrimp }, { type: "SET_EXPORTS", exports: true }], back).at).toBe("to_plan");
  });

  test("a short text is refused without a request", () => {
    const f = run([{ type: "SEND", text: "ab" }], home());
    expect(f.at).toBe("start");
    expect(f.ctx.problem).toBe("too_short");
    expect(effect(f)).toBeNull();
    expect(run([{ type: "SEND", text: "x".repeat(1201) }], home()).ctx.problem).toBe("too_short");
    expect(run([{ type: "PICK", product: tshirt }], f).ctx.problem).toBeNull();
  });
});

describe("home: the sentence path", () => {
  test("sending asks for one intake turn, in English, with no history", () => {
    const f = run([{ type: "SEND", text: "  I make cotton T-shirts in Tiruppur  ", spokenIn: "ta-IN" }], home());
    expect(f.at).toBe("sending");
    expect(effect(f)).toEqual({ type: "intake", body: { text: "I make cotton T-shirts in Tiruppur", language: "ta-IN", reply: "en", owner_language: "", asked: "", history: [] } });
  });

  test("one sentence gives all three facts and nothing is saved: the plan opens with no tap, marked as not yet looked at", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ state: "TN", exports: false }) }], sending());
    expect(f.at).toBe("to_plan");
    expect(f.ctx.unchecked).toBe(true);
    expect(f.ctx.text).toBe("");
    expect(f.ctx.saved).toEqual({ stage: "not_exporting", state: "TN", products: [tshirt], done: {} });
    expect(effect(f)).toEqual({ type: "goto", path: "plan/" });
    // the plan page is told, and shows "This is what we understood" on its strip
    const there = run([{ type: "INIT", page: "plan", lang: "en", saved: f.ctx.saved, query: {}, on: "2026-12-31", unchecked: true }]);
    expect([there.at, there.ctx.unchecked]).toEqual(["plan_loading", true]);
    expect(plan(f.ctx.saved).ctx.unchecked).toBe(false);
    // a plan opened from someone else's link is never marked
    expect(run([{ type: "INIT", page: "plan", lang: "en", saved: mine, query: { code: "030617", stage: "exporting" }, on: "2026-12-31", unchecked: true }]).ctx.unchecked).toBe(false);
  });

  test("all three facts, but a plan is saved: the answers are shown first, and nothing is replaced without a tap", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ products: [shrimp], state: "AP", exports: true }) }], sending(mine));
    expect([f.at, asks(f.ctx), complete(f.ctx.draft)]).toEqual(["asking", "confirm", true]);
    expect(f.ctx.saved).toBe(mine);
    const changed = run([{ type: "EDIT", question: "state" }, { type: "SET_STATE", state: "KA" }], f); // a tap only changes the answer
    expect([changed.at, asks(changed.ctx), changed.ctx.saved]).toEqual(["asking", "confirm", mine]);
    const gone = transition(changed, { type: "GO" });
    expect(gone.at).toBe("to_plan");
    expect(gone.ctx.unchecked).toBe(false);
    expect(gone.ctx.saved).toEqual({ stage: "exporting", state: "KA", products: [shrimp], done: mine.done });
  });

  test("a remembered answer is not the sentence's answer: a returning visitor's new product is shown first", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ products: [shrimp] }) }], sending(mine)); // the state and the stage come from the saved plan
    expect([f.at, asks(f.ctx)]).toEqual(["asking", "confirm"]);
  });

  test("one fact given: only the other is asked, and its answer opens the plan", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ exports: true }) }], sending());
    expect([f.at, asks(f.ctx)]).toEqual(["asking", "state"]);
    expect(transition(f, { type: "SET_STATE", state: "MH" }).at).toBe("to_plan");
    const g = run([{ type: "INTAKE_OK", facts: facts({ state: "TS" }) }], sending());
    expect([g.at, asks(g.ctx)]).toEqual(["asking", "exports"]);
    expect(transition(g, { type: "SET_EXPORTS", exports: true }).at).toBe("to_plan");
  });

  test("not a business", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ isBusiness: false, products: [] }) }], sending());
    expect(f.at).toBe("start");
    expect(f.ctx.problem).toBe("not_business");
    expect(f.ctx.text).toBe("I make towels");
  });

  test("no product: back to the box, the state and stage heard are kept", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ products: [], state: "RJ", exports: true }) }], sending());
    expect(f.at).toBe("start");
    expect(f.ctx.problem).toBe("no_product");
    expect(f.ctx.text).toBe("I make towels");
    expect(f.ctx.draft.state).toBe("RJ");
    expect(f.ctx.draft.stage).toBe("exporting");
    const picked = transition(f, { type: "PICK", product: tshirt });
    expect(complete(picked.ctx.draft)).toBe(true);
  });

  test("failure", () => {
    const f = run([{ type: "INTAKE_FAIL" }], sending());
    expect(f.at).toBe("start");
    expect(f.ctx.problem).toBe("intake_down");
    expect(f.ctx.text).toBe("I make towels");
    expect(run([{ type: "SEND", text: "I make towels" }], f).ctx.problem).toBeNull();
  });

  // The API's 402 (docs/DEPLOY.md): the same row as any failure, with a problem that says whose allowance is used up.
  test("failure because an allowance is used up", () => {
    for (const scope of ["visitor", "address", "site"] as const) {
      const f = run([{ type: "INTAKE_FAIL", spent: scope }], sending());
      expect(rowOf(sending(), { type: "INTAKE_FAIL", spent: scope })).toBe(15);
      expect(f.at).toBe("start");
      expect(f.ctx.problem).toBe(`spent_${scope}`);
      expect(spentScope(f.ctx.problem)).toBe(scope);
      expect(f.ctx.text).toBe("I make towels"); // the sentence stays in the box, and its matches under it
      expect(effect(f)).toBeNull(); // nothing is asked again by itself
      // typing a product name still works
      const picked = transition(f, { type: "PICK", product: tshirt });
      expect([picked.at, picked.ctx.problem]).toEqual(["asking", null]);
    }
    // a scope this page does not know is an ordinary failure
    expect(run([{ type: "INTAKE_FAIL", spent: "planet" as never }], sending()).ctx.problem).toBe("intake_down");
  });

  test("an unclear product: choosing settles it", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ products: [], pending: towels }) }], sending());
    expect(f.at).toBe("asking");
    expect(asks(f.ctx)).toBe("closest");
    const chosen = transition(f, { type: "CHOOSE", choice: 1 });
    expect(chosen.at).toBe("asking");
    expect(chosen.ctx.draft.products).toEqual([{ name: "towels", hs6: "630491", code: "63049190" }]);
    expect(chosen.ctx.draft.pending).toEqual([]);
    expect(asks(chosen.ctx)).toBe("state");
    // answers given before the choice do not open the plan while a choice is still open
    const early = run([{ type: "SET_STATE", state: "TN" }, { type: "SET_EXPORTS", exports: false }], f);
    expect(early.at).toBe("asking");
    expect(complete(early.ctx.draft)).toBe(false);
    expect(transition(early, { type: "GO" })).toBe(early);
    expect(transition(early, { type: "CHOOSE", choice: 0 }).at).toBe("to_plan");
  });

  test("None of these, with no other product, leads back to the box", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ products: [], pending: towels }) }, { type: "CHOOSE", choice: null }], sending());
    expect(f.at).toBe("start");
    expect(f.ctx.problem).toBe("no_product");
    expect(f.ctx.draft.pending).toEqual([]);
  });

  test("None of these, with another product settled, only drops the unclear one", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ pending: towels }) }, { type: "CHOOSE", choice: null }], sending());
    expect(f.at).toBe("asking");
    expect(f.ctx.draft.products).toEqual([tshirt]);
  });
});

describe("no business yet", () => {
  test("the chip, then Skip, opens the holding screen", () => {
    const asked = run([{ type: "NO_BUSINESS" }], home());
    expect(asked.at).toBe("asking");
    expect(asks(asked.ctx)).toBe("state");
    expect(transition(asked, { type: "SET_EXPORTS", exports: true })).toBe(asked);
    const gone = transition(asked, { type: "SKIP_STATE" });
    expect(gone.at).toBe("to_plan");
    expect(gone.ctx.saved).toEqual({ stage: "no_business", state: undefined, products: [], done: {} });
    expect(effect(gone)).toEqual({ type: "goto", path: "plan/" });
    expect(shareQuery(gone.ctx.draft)).toBe("stage=no_business");
    expect(prepares(gone)).toEqual([]); // the holding screen needs no request
    const there = plan(gone.ctx.saved, { stage: "no_business" });
    expect(there.at).toBe("plan_hold");
    expect(there.ctx.shared).toBe(false);
    expect(effect(there)).toBeNull(); // the holding screen needs no request
  });

  test("with a state", () => {
    const gone = run([{ type: "NO_BUSINESS" }, { type: "SET_STATE", state: "KL" }], home());
    expect(shareQuery(gone.ctx.draft)).toBe("stage=no_business&state=KL");
    expect(asks(gone.ctx)).toBe("confirm"); // never the export question
  });

  test("picking a product afterwards drops the no-business answer", () => {
    const f = run([{ type: "NO_BUSINESS" }, { type: "BACK" }, { type: "PICK", product: tshirt }], home());
    expect(f.ctx.draft.stage).toBeUndefined();
    expect(asks(f.ctx)).toBe("state");
    expect(asks(transition(f, { type: "SKIP_STATE" }).ctx)).toBe("exports");
    expect(home(hold).ctx.draft.stage).toBeUndefined();
  });
});

describe("returning visitor", () => {
  test("home starts with the saved plan known and the answers remembered", () => {
    const f = home(mine);
    expect(f.at).toBe("start");
    expect(hasSubject(f.ctx.saved)).toBe(true);
    expect(progress(f.ctx.saved)).toEqual({ done: 1, total: 3 });
    expect(f.ctx.draft).toEqual({ stage: "not_exporting", state: "TN", stateAnswered: true, products: [], pending: [] });
    expect(f.ctx.saved).toBe(mine); // nothing to write
  });

  test("Continue opens the saved plan and changes nothing saved", () => {
    const f = run([{ type: "CONTINUE" }], home(mine));
    expect(f.at).toBe("to_plan");
    expect(f.ctx.saved).toBe(mine);
    expect(effect(f)).toEqual({ type: "goto", path: "plan/" });
    expect(prepares(f)).toEqual([{ stage: "not_exporting", codes: ["610910"], state: "TN", lang: "en" }]);
  });

  test("a new pick keeps ticks and drops the old plan until the new one loads", () => {
    const f = run([{ type: "PICK", product: shrimp }, { type: "GO" }], home(mine));
    expect(f.at).toBe("to_plan");
    expect(f.ctx.saved).toEqual({ stage: "not_exporting", state: "TN", products: [shrimp], done: mine.done });
    expect(f.ctx.saved.plan).toBeUndefined();
  });

  test("Start again clears stage, state, products, ticks and plan", () => {
    const f = run([{ type: "START_AGAIN" }], home(mine));
    expect(f.at).toBe("start");
    expect(f.ctx.saved).toEqual({ products: [], done: {} });
    expect(f.ctx.saved.stage).toBeUndefined();
    expect(f.ctx.saved.plan).toBeUndefined();
    expect(f.ctx.draft).toEqual({ stateAnswered: false, products: [], pending: [] });
    expect(hasSubject(f.ctx.saved)).toBe(false);
  });

  test("the Change path: a tap only changes the answer, Show my plan moves on", () => {
    const f = home(mine, { change: "1" });
    expect(f.at).toBe("asking");
    expect(f.ctx.draft).toEqual({ stage: "not_exporting", state: "TN", stateAnswered: true, products: [tshirt], pending: [] });
    const changed = transition(f, { type: "SET_STATE", state: "KA" });
    expect(changed.at).toBe("asking");
    expect(changed.ctx.saved).toBe(mine);
    const gone = transition(changed, { type: "GO" });
    expect(gone.at).toBe("to_plan");
    expect(gone.ctx.saved.state).toBe("KA");
    expect(gone.ctx.saved.plan).toBeUndefined();
    // going on without a change keeps the saved plan
    expect(transition(f, { type: "GO" }).ctx.saved.plan).toEqual(mine.plan);
  });

  test("change=1 with nothing saved is an ordinary start", () => {
    expect(home(none, { change: "1" }).at).toBe("start");
  });

  test("a v1 answer is remembered for the exports question", () => {
    const f = run([{ type: "PICK", product: tshirt }], home(migrate({ exporting: "yes" })));
    expect(f.ctx.draft.stage).toBe("exporting");
    expect(asks(f.ctx)).toBe("state");
  });
});

describe("/plan entry", () => {
  const q = { code: "610910", stage: "not_exporting", state: "TN" };

  test("valid link, nothing saved: the link becomes this device's plan", () => {
    const f = plan(none, q);
    expect(f.at).toBe("plan_loading");
    expect(f.ctx.shared).toBe(false);
    expect(f.ctx.saved).toEqual({ stage: "not_exporting", state: "TN", products: [{ name: "", hs6: "610910" }], done: {} });
    expect(effect(f)).toEqual({ type: "plan", body: { stage: "not_exporting", codes: ["610910"], state: "TN", lang: "en" } });
    const ready = transition(f, planOk);
    expect(ready.at).toBe("plan_ready");
    expect(ready.ctx.saved.plan).toEqual({ asOf: "2026-12-28", actions: ["dgft-account", "iec-apply", "eu-deal-read"] });
    expect(ready.ctx.saved.products[0].name).toBe("T-shirts, singlets and other vests; of cotton, knitted or crocheted");
    expect(ready.ctx.draft.products[0].name).toBe(ready.ctx.saved.products[0].name);
    expect(ready.ctx.loaded).toEqual((planOk as { plan: unknown }).plan);
  });

  test("a v1 profile with a stage but no product still adopts a link", () => {
    const f = plan(migrate({ exporting: "yes" }), q);
    expect(f.ctx.shared).toBe(false);
    expect(f.ctx.saved.stage).toBe("not_exporting");
  });

  test("valid link equal to the saved plan: own plan, names from the saved one", () => {
    const f = plan(mine, q);
    expect(f.at).toBe("plan_loading");
    expect(f.ctx.shared).toBe(false);
    expect(f.ctx.saved).toBe(mine);
    expect(f.ctx.draft.products).toEqual([tshirt]);
  });

  test("valid link, a different plan saved: shared, nothing saved changes", () => {
    const f = plan(mine, { code: "03061710", stage: "exporting", state: "AP" });
    expect(f.at).toBe("plan_loading");
    expect(f.ctx.shared).toBe(true);
    expect(f.ctx.saved).toBe(mine);
    expect(f.ctx.draft.products).toEqual([{ name: "", hs6: "030617", code: "03061710" }]);
    expect(planRequest(f.ctx)).toEqual({ stage: "exporting", codes: ["03061710"], state: "AP", lang: "en" });
    const ready = transition(f, planOk);
    expect(ready.ctx.saved).toBe(mine);
    // the same codes with another state or stage is also a different plan
    expect(plan(mine, { ...q, state: "KA" }).ctx.shared).toBe(true);
    expect(plan(mine, { ...q, stage: "exporting" }).ctx.shared).toBe(true);
    expect(plan(mine, { code: "610910", stage: "not_exporting" }).ctx.shared).toBe(true);
  });

  test("a link with ticks, nothing saved: the plan and its ticks become this device's, dated today", () => {
    const f = plan(none, { ...q, done: "dgft-account,iec-apply" });
    expect(f.ctx.shared).toBe(false);
    expect(f.ctx.theirs).toEqual([]);
    expect(f.ctx.saved.done).toEqual({ "dgft-account": "2026-12-31", "iec-apply": "2026-12-31" });
    expect(progress(transition(f, planOk).ctx.saved)).toEqual({ done: 2, total: 3 });
    // ticks that are not step ids are not read, and the plan still opens
    expect(plan(none, { ...q, done: "Lakshmi Exports" }).ctx.saved.done).toEqual({});
    expect(plan(none, { ...q, done: "Lakshmi Exports" }).at).toBe("plan_loading");
  });

  test("a link with ticks to the plan saved here: own plan when this device has every one of them", () => {
    const f = plan(mine, { ...q, done: "dgft-account" });
    expect(f.ctx.shared).toBe(false);
    expect(f.ctx.saved).toBe(mine);
    expect(f.ctx.theirs).toEqual([]);
  });

  test("a link with a tick this device does not have: shown as the sender's, nothing saved changes", () => {
    const f = run([planOk], plan(mine, { ...q, done: "dgft-account,iec-apply" }));
    expect(f.ctx.shared).toBe(true);
    expect(f.ctx.theirs).toEqual(["dgft-account", "iec-apply"]);
    expect(f.ctx.saved).toBe(mine);
    expect(f.ctx.draft.products).toEqual([tshirt]); // the saved names
    expect(shareQuery(f.ctx.draft, f.ctx.theirs)).toBe("code=610910&stage=not_exporting&state=TN&done=dgft-account,iec-apply");
    expect(transition(f, { type: "TICK", id: "eu-deal-read", done: true, on: "2026-12-31" })).toBe(f);
    const adopted = transition(f, { type: "ADOPT", on: "2026-12-31" });
    expect(adopted.ctx.shared).toBe(false);
    expect(adopted.ctx.theirs).toEqual([]);
    expect(adopted.ctx.saved.done).toEqual({ "dgft-account": "2026-12-29", "iec-apply": "2026-12-31" }); // an own tick keeps its day
    expect(adopted.ctx.saved.plan).toEqual(mine.plan);
  });

  test("a different plan with ticks: the sender's ticks are shown, and adopting adds them to the ticks kept here", () => {
    const other: Event = { type: "PLAN_OK", plan: { asOf: "2026-12-28", actions: ["refund-rate", "trade-connect", "origin-proof"], names: {} } };
    const f = run([other], plan(mine, { code: "030617", stage: "exporting", state: "AP", done: "trade-connect" }));
    expect(f.ctx.shared).toBe(true);
    expect(f.ctx.theirs).toEqual(["trade-connect"]);
    expect(f.ctx.saved).toBe(mine);
    const adopted = transition(f, { type: "ADOPT", on: "2026-12-31" });
    expect(adopted.ctx.saved.done).toEqual({ "dgft-account": "2026-12-29", "trade-connect": "2026-12-31" });
    expect(progress(adopted.ctx.saved)).toEqual({ done: 1, total: 3 });
    // while the plan could not load (row 35) the ticks are taken all the same
    const failed = run([{ type: "PLAN_FAIL", reason: "down" }, { type: "ADOPT", on: "2026-12-31" }], plan(mine, { code: "030617", stage: "exporting", done: "trade-connect" }));
    expect(failed.ctx.saved.done["trade-connect"]).toBe("2026-12-31");
  });

  test("a no-business link carries no ticks", () => {
    expect(plan(none, { stage: "no_business", done: "dgft-account" }).ctx.saved.done).toEqual({});
    expect(plan(hold, { stage: "no_business", done: "dgft-account" }).ctx.shared).toBe(false);
  });

  test("no valid link, a plan saved: the saved plan", () => {
    for (const query of [{}, { code: "61091", stage: "not_exporting" }, { code: "610910", stage: "selling" }, { stage: "exporting" }, { code: "610910,610990,620520,030617", stage: "exporting" }]) {
      const f = plan(mine, query);
      expect(f.at).toBe("plan_loading");
      expect(f.ctx.shared).toBe(false);
      expect(f.ctx.draft.products).toEqual([tshirt]);
    }
    expect(plan(hold).at).toBe("plan_hold");
  });

  test("no valid link, nothing saved: empty", () => {
    const f = plan(none, { code: "abc", stage: "exporting" });
    expect(f.at).toBe("plan_empty");
    expect(effect(f)).toBeNull();
    expect(plan(migrate({ exporting: "yes" })).at).toBe("plan_empty");
  });

  test("an unknown state in a link is dropped, not an error", () => {
    const f = plan(none, { code: "610910", stage: "exporting", state: "XX" });
    expect(f.at).toBe("plan_loading");
    expect(f.ctx.draft.state).toBeUndefined();
  });

  test("a no-business link over a saved plan is shown as shared, and can be adopted", () => {
    const f = plan(mine, { stage: "no_business" });
    expect(f.at).toBe("plan_hold");
    expect(f.ctx.shared).toBe(true);
    const adopted = transition(f, { type: "ADOPT", on: "2026-12-31" });
    expect(adopted.at).toBe("plan_hold");
    expect(adopted.ctx.shared).toBe(false);
    expect(adopted.ctx.saved).toEqual({ stage: "no_business", state: undefined, products: [], done: mine.done });
  });
});

describe("on the plan", () => {
  const ready = run([planOk], plan(mine));

  test("tick on and off", () => {
    const on = transition(ready, { type: "TICK", id: "iec-apply", done: true, on: "2026-12-29" });
    expect(on.ctx.saved.done).toEqual({ "dgft-account": "2026-12-29", "iec-apply": "2026-12-29" });
    expect(progress(on.ctx.saved)).toEqual({ done: 2, total: 3 });
    const off = transition(on, { type: "TICK", id: "dgft-account", done: false, on: "2026-12-30" });
    expect(off.ctx.saved.done).toEqual({ "iec-apply": "2026-12-29" });
    expect(off.at).toBe("plan_ready");
  });

  test("a tick is refused for an unknown step and on a shared plan", () => {
    expect(transition(ready, { type: "TICK", id: "nope", done: true, on: "2026-12-29" })).toBe(ready);
    const shared = run([planOk], plan(mine, { code: "030617", stage: "exporting" }));
    expect(shared.ctx.shared).toBe(true);
    expect(transition(shared, { type: "TICK", id: "dgft-account", done: true, on: "2026-12-29" })).toBe(shared);
  });

  test("adopting a shared plan saves it with its steps", () => {
    const other: Event = { type: "PLAN_OK", plan: { asOf: "2026-12-28", actions: ["refund-rate", "trade-connect", "origin-proof"], names: { "030617": "Frozen shrimps and prawns" } } };
    const shared = run([other], plan(mine, { code: "030617", stage: "exporting", state: "AP" }));
    expect(shared.ctx.saved).toBe(mine);
    const adopted = transition(shared, { type: "ADOPT", on: "2026-12-31" });
    expect(adopted.at).toBe("plan_ready");
    expect(adopted.ctx.shared).toBe(false);
    expect(adopted.ctx.saved).toEqual({ stage: "exporting", state: "AP", products: [{ name: "Frozen shrimps and prawns", hs6: "030617" }], done: mine.done, plan: { asOf: "2026-12-28", actions: ["refund-rate", "trade-connect", "origin-proof"] } });
    expect(transition(adopted, { type: "TICK", id: "trade-connect", done: true, on: "2026-12-29" }).ctx.saved.done["trade-connect"]).toBe("2026-12-29");
  });

  test("adopting while the plan could not load saves the answers without steps", () => {
    const failed = run([{ type: "PLAN_FAIL", reason: "down" }, { type: "ADOPT", on: "2026-12-31" }], plan(mine, { code: "030617", stage: "exporting" }));
    expect(failed.at).toBe("plan_error");
    expect(failed.ctx.saved.products).toEqual([{ name: "", hs6: "030617" }]);
    expect(failed.ctx.saved.plan).toBeUndefined();
  });

  test("a 400 shows the empty screen; anything else can be tried again", () => {
    expect(run([{ type: "PLAN_FAIL", reason: "bad" }], plan(mine)).at).toBe("plan_empty");
    const down = run([{ type: "PLAN_FAIL", reason: "down" }], plan(mine));
    expect(down.at).toBe("plan_error");
    expect(effect(down)).toBeNull();
    // the saved steps can still be ticked while the server is away
    expect(transition(down, { type: "TICK", id: "iec-apply", done: true, on: "2026-12-29" }).ctx.saved.done["iec-apply"]).toBe("2026-12-29");
    const again = transition(down, { type: "RETRY" });
    expect(again.at).toBe("plan_loading");
    expect(effect(again)).toEqual({ type: "plan", body: { stage: "not_exporting", codes: ["610910"], state: "TN", lang: "en" } });
    expect(transition(again, planOk).at).toBe("plan_ready");
  });

  test("a long product name from the server is cut before it is saved", () => {
    const long: Event = { type: "PLAN_OK", plan: { asOf: "2026-12-28", actions: [], names: { "030617": "Crustaceans; ".repeat(20) } } };
    const f = run([long], plan(none, { code: "030617", stage: "exporting" }));
    expect(f.ctx.saved.products[0].name.length).toBe(80);
    expect(migrate({ v: 2, ...f.ctx.saved }).products).toHaveLength(1);
    expect(progress(f.ctx.saved)).toBeNull();
  });
});

describe("offline", () => {
  test("the typed path needs no server until the plan, and the plan address carries everything", () => {
    const gone = run([{ type: "PICK", product: tshirt }, { type: "SET_EXPORTS", exports: false }, { type: "SET_STATE", state: "TN" }], home());
    const query = Object.fromEntries(new URLSearchParams(shareQuery(gone.ctx.draft)));
    // storage blocked: the plan page reads nothing saved and still knows what to show
    const there = plan(none, query);
    expect(there.at).toBe("plan_loading");
    const down = transition(there, { type: "PLAN_FAIL", reason: "down" });
    expect(down.at).toBe("plan_error");
    expect(progress(down.ctx.saved)).toBeNull();
  });

  test("with a saved plan the steps survive a failed load", () => {
    const down = run([{ type: "PLAN_FAIL", reason: "down" }], plan(mine));
    expect(down.ctx.saved.plan).toEqual(mine.plan);
    expect(progress(down.ctx.saved)).toEqual({ done: 1, total: 3 });
  });
});

describe("migrate", () => {
  test("v1 yes, no and without an answer", () => {
    expect(migrate({ exporting: "yes", iec: "active", checked: "2026-12-01" })).toEqual({ v: 2, stage: "exporting", products: [], done: {}, iec: "active", checked: "2026-12-01" });
    expect(migrate({ exporting: "no" })).toEqual({ v: 2, stage: "not_exporting", products: [], done: {} });
    expect(migrate({ iec: "none" })).toEqual({ v: 2, products: [], done: {}, iec: "none" });
    expect(migrate({ exporting: "maybe", iec: "expired" })).toEqual({ v: 2, products: [], done: {} });
  });

  test("junk becomes the empty profile and never throws", () => {
    for (const junk of [null, undefined, 7, "x", [], [1], { v: 3, stage: "exporting" }, { v: "2" }]) expect(migrate(junk)).toEqual(EMPTY);
  });

  test("a v2 with bad parts is cleaned", () => {
    const got = migrate({
      v: 2,
      stage: "selling",
      state: "XX",
      products: [
        { name: "ok", hs6: "610910", code: "61091000" },
        { name: "bad code", hs6: "610910", code: "62052000" },
        { name: "x".repeat(81), hs6: "610910" },
        { name: "five", hs6: "61091" },
        null,
        { name: "b", hs6: "030617" },
        { name: "fourth", hs6: "090111" },
      ],
      iec: "active",
      checked: "yesterday",
      done: { "iec-apply": "2026-12-29", "Bad Id": "2026-12-29", "eu-deal-read": true },
      plan: { asOf: "2026-12-28", actions: ["a", "b", "c", "d", "e", "f", "g"] },
      firm: "Lakshmi Exports",
    });
    expect(got).toEqual({
      v: 2,
      products: [{ name: "ok", hs6: "610910", code: "61091000" }, { name: "bad code", hs6: "610910" }, { name: "b", hs6: "030617" }],
      done: { "iec-apply": "2026-12-29" },
      iec: "active",
    });
  });

  test("a good v2 is kept as it is", () => {
    const good = { v: 2, ...mine, iec: "none" };
    expect(migrate(JSON.parse(JSON.stringify(good)))).toEqual(good);
    expect(migrate({ v: 2, stage: "no_business", products: [], done: {} }).stage).toBe("no_business");
  });
});

describe("readIntake", () => {
  const line = (code: string, description: string, group: string) => ({ code, description, group });
  const res = (products: IntakeResponse["products"], over: Partial<IntakeResponse> = {}): IntakeResponse => ({ is_business: true, state: "", exports_already: "unknown", products, ...over });

  test("one line settles the product with its code", () => {
    const f = readIntake(res([{ name: "cotton T-shirts", kind: "own", lines: [line("61091000", "Of cotton", "Apparel > T-shirts, singlets and other vests")] }], { state: "TN", exports_already: "no" }));
    expect(f).toEqual({ isBusiness: true, products: [{ name: "cotton T-shirts", hs6: "610910", code: "61091000" }], pending: [], state: "TN", exports: false });
  });

  test("several lines under one six-digit code settle it without a code", () => {
    const f = readIntake(res([{ name: "shrimp", kind: "own", lines: [line("03061711", "Scampi", "Fish > Shrimps"), line("03061719", "Other", "Fish > Shrimps")] }], { exports_already: "yes" }));
    expect(f.products).toEqual([{ name: "shrimp", hs6: "030617" }]);
    expect(f.pending).toEqual([]);
    expect(f.exports).toBe(true);
  });

  test("lines under two codes make a pending choice", () => {
    const f = readIntake(
      res([
        {
          name: "towels",
          kind: "own",
          lines: [
            line("63026010", "Towels of terry", "Textiles > Made-ups > Toilet and kitchen linen"),
            line("63026090", "Other", "Textiles > Made-ups > Toilet and kitchen linen"),
            line("63049190", "Other, knitted", "Textiles > Made-ups > Furnishing articles"),
          ],
        },
      ]),
    );
    expect(f.products).toEqual([]);
    expect(f.pending).toEqual([
      {
        name: "towels",
        choices: [
          { hs6: "630260", label: "Toilet and kitchen linen", under: "Textiles" },
          { hs6: "630491", code: "63049190", label: "Other, knitted", under: "Furnishing articles" },
        ],
      },
    ]);
  });

  test("more than four groups: the first four", () => {
    const lines = ["630260", "630491", "630291", "630293", "630299", "630710"].map((h, i) => line(h + "10", "kind " + i, "Made-ups > group " + i));
    const f = readIntake(res([{ name: "towels", kind: "own", lines }]));
    expect(f.pending[0].choices.map((c) => c.hs6)).toEqual(["630260", "630491", "630291", "630293"]);
  });

  test("related products, products without lines and anything past three are ignored", () => {
    const own = (name: string, code: string) => ({ name, kind: "own" as const, lines: [line(code, "x", "g")] });
    const f = readIntake(res([{ name: "bags", kind: "related", lines: [line("42022100", "Leather", "Bags")] }, { name: "nothing", kind: "own", lines: [] }, own("a", "61091000"), own("b", "61099010"), own("c", "62052000"), own("d", "03061711")]));
    expect(f.products.map((p) => p.name)).toEqual(["a", "b", "c"]);
    expect(readIntake(res([{ name: "bags", kind: "related", lines: [line("42022100", "Leather", "Bags")] }])).products).toEqual([]);
  });

  test("an unknown state and an unknown exports answer are dropped", () => {
    const f = readIntake(res([], { state: "Atlantis", exports_already: "unknown" }));
    expect(f.state).toBeUndefined();
    expect(f.exports).toBeUndefined();
    expect(readIntake({ is_business: false, state: "", exports_already: "unknown" })).toEqual({ isBusiness: false, products: [], pending: [] });
    expect(readIntake({} as IntakeResponse).isBusiness).toBe(false);
  });

  test("a name that carries a PAN never reaches the facts", () => {
    const f = readIntake(res([{ name: "Lakshmi Exports ABCDE1234F", kind: "own", lines: [line("61091000", "Of cotton", "T-shirts")] }]));
    expect(f.products).toEqual([{ name: "", hs6: "610910", code: "61091000" }]);
  });
});

describe("readSpent", () => {
  const body = (scope: unknown, code: unknown = "budget_exhausted") => ({ error: { code, scope, message: "…", retry_at: null } });
  test("402 with budget_exhausted names whose allowance", () => {
    expect(readSpent(402, body("visitor"))).toBe("visitor");
    expect(readSpent(402, body("address"))).toBe("address");
    expect(readSpent(402, body("site"))).toBe("site");
  });
  test("anything else is an ordinary failure", () => {
    expect(readSpent(402, body("planet"))).toBeUndefined();
    expect(readSpent(402, body("visitor", "other"))).toBeUndefined();
    expect(readSpent(402, null)).toBeUndefined();
    expect(readSpent(402, "Payment Required")).toBeUndefined();
    expect(readSpent(403, { error: { code: "cross_site", message: "…" } })).toBeUndefined(); // the Worker's refusal of a cross-site POST
    expect(readSpent(502, { error: { code: "api_offline", message: "…" } })).toBeUndefined(); // the Worker could not reach the API
    expect(readSpent(502, body("visitor"))).toBeUndefined();
    expect(readSpent(429, null)).toBeUndefined();
  });
  test("spentScope reads only the three problems", () => {
    expect(spentScope("spent_site")).toBe("site");
    expect(spentScope("intake_down")).toBeNull();
    expect(spentScope("voice_down")).toBeNull();
    expect(spentScope(null)).toBeNull();
  });
});

describe("small pure functions", () => {
  test("safeName", () => {
    expect(safeName("cotton T-shirts")).toBe("cotton T-shirts");
    expect(safeName("shirts ABCDE1234F")).toBe("");
    expect(safeName("shirts abcde1234f")).toBe("");
    expect(safeName("IEC 0512345678")).toBe("");
    expect(safeName("x".repeat(200))).toHaveLength(80);
  });

  test("progress", () => {
    expect(progress(none)).toBeNull();
    expect(progress({ ...mine, plan: { asOf: "2026-12-28", actions: [] } })).toBeNull();
    expect(progress(mine)).toEqual({ done: 1, total: 3 });
    expect(progress({ ...mine, done: { other: "2026-12-29" } })).toEqual({ done: 0, total: 3 });
  });

  test("shareQuery and parseQuery round-trip", () => {
    const drafts: Draft[] = [
      { stage: "not_exporting", state: "TN", stateAnswered: true, products: [{ name: "", hs6: "610910" }], pending: [] },
      { stage: "exporting", stateAnswered: true, products: [{ name: "", hs6: "030617", code: "03061710" }, { name: "", hs6: "610910" }], pending: [] },
      { stage: "no_business", state: "KL", stateAnswered: true, products: [], pending: [] },
      { stage: "no_business", stateAnswered: true, products: [], pending: [] },
    ];
    expect(drafts.map((d) => shareQuery(d))).toEqual(["code=610910&stage=not_exporting&state=TN", "code=03061710,610910&stage=exporting", "stage=no_business&state=KL", "stage=no_business"]);
    for (const d of drafts) expect(parseQuery(Object.fromEntries(new URLSearchParams(shareQuery(d))))).toEqual(d);
    expect(parseQuery({})).toBeNull();
    expect(parseQuery({ stage: "exporting", code: "" })).toBeNull();
    expect(parseQuery({ stage: "exporting", code: "6109100" })).toBeNull();
  });

  test("a link carries the ticked steps, and only step ids are read back", () => {
    const d: Draft = { stage: "not_exporting", state: "TN", stateAnswered: true, products: [{ name: "", hs6: "610910" }], pending: [] };
    expect(ticked(mine)).toEqual(["dgft-account"]);
    expect(ticked({ ...mine, done: { "eu-deal-read": "2026-12-30", "dgft-account": "2026-12-29", other: "2026-12-29" } })).toEqual(["dgft-account", "eu-deal-read"]); // the plan's order, and only its steps
    expect(ticked(none)).toEqual([]);
    expect(shareQuery(d, ["dgft-account", "iec-apply"])).toBe("code=610910&stage=not_exporting&state=TN&done=dgft-account,iec-apply");
    expect(shareQuery(d, [])).toBe("code=610910&stage=not_exporting&state=TN");
    expect(shareQuery({ stage: "no_business", stateAnswered: true, products: [], pending: [] }, ["dgft-account"])).toBe("stage=no_business");
    const back = Object.fromEntries(new URLSearchParams(shareQuery(d, ["dgft-account", "iec-apply"])));
    expect(parseQuery(back)).toEqual(d);
    expect(parseDone(back)).toEqual(["dgft-account", "iec-apply"]);
    expect(parseDone({})).toEqual([]);
    expect(parseDone({ done: "" })).toEqual([]);
    expect(parseDone({ done: "iec-apply,iec-apply" })).toEqual(["iec-apply"]);
    // anything that is not a step id drops the whole list: a name, a PAN, a space, a capital letter, markup
    for (const bad of ["iec-apply,Lakshmi Exports", "ABCDE1234F", "iec apply", "iec-apply,", "<script>", "a".repeat(41), Array.from({ length: 19 }, (_, i) => "s" + i).join(","), "a,".repeat(400)]) expect(parseDone({ done: bad })).toEqual([]);
    expect(parseDone({ done: Array.from({ length: 18 }, (_, i) => "s" + i).join(",") })).toHaveLength(18);
  });

  test("the state lists", () => {
    expect(STATES).toHaveLength(36);
    expect(COMMON_STATES).toHaveLength(8);
    for (const s of COMMON_STATES) expect(STATES).toContain(s);
  });

  test("a plan answer is cleaned and summed up", () => {
    expect(cleanPlan(null)).toBeNull();
    expect(cleanPlan({ as_of: "soon" })).toBeNull();
    const p = cleanPlan({ as_of: "2026-12-28", deal: { id: "eu", status: "signed", since: "16 Dec 2026" }, products: [{ code: "610910", hs6: "610910", name: "T-shirts", heading: "" }], actions: [{ id: "dgft-account" }, { id: "Bad Id" }], insights: null })!;
    expect(p.insights).toEqual([]);
    expect(p.help).toEqual([]);
    expect(summary(p)).toEqual({ asOf: "2026-12-28", actions: ["dgft-account"], names: { "610910": "T-shirts" } });
  });
});

describe("getting the plan ready early", () => {
  const body = { stage: "not_exporting", codes: ["610910"], state: "TN", lang: "en" };
  test("nothing while the state is still open: it has 37 answers", () => {
    expect(prepares(run([{ type: "PICK", product: tshirt }], home()))).toEqual([]);
    expect(prepares(home())).toEqual([]);
  });
  test("both plans while only the export answer is open", () => {
    const f = run([{ type: "PICK", product: tshirt }, { type: "SET_STATE", state: "TN" }], home());
    expect(prepares(f)).toEqual([{ ...body, stage: "exporting" }, body]);
  });
  test("the one plan when every answer is in, and on the way to it", () => {
    const f = run([{ type: "PICK", product: tshirt }, { type: "SET_STATE", state: "TN" }, { type: "SET_EXPORTS", exports: false }], home());
    expect([f.at, prepares(f)]).toEqual(["to_plan", [body]]);
    expect(prepares(home(mine, { change: "1" }))).toEqual([body]);
  });
  test("the saved plan for a returning visitor", () => {
    expect(prepares(home(mine))).toEqual([body]);
    expect(savedRequest(mine, "hi")).toEqual({ ...body, lang: "hi" });
    expect(savedRequest(hold, "en")).toBeNull();
    expect(savedRequest(none, "en")).toBeNull();
  });
  test("not while an unclear product is open", () => {
    const f = run([{ type: "INTAKE_OK", facts: facts({ products: [], pending: towels, state: "TN" }) }], sending());
    expect(prepares(f)).toEqual([]);
  });
  test("a plan read again behind the page replaces the first answer and keeps the ticks", () => {
    const ready = run([planOk, { type: "TICK", id: "iec-apply", done: true, on: "2026-12-29" }], plan(mine));
    const again = transition(ready, { type: "PLAN_OK", plan: { asOf: "2026-12-30", actions: ["dgft-account", "iec-apply"], names: {} } });
    expect([again.at, again.ctx.saved.plan, again.ctx.saved.done["iec-apply"]]).toEqual(["plan_ready", { asOf: "2026-12-30", actions: ["dgft-account", "iec-apply"] }, "2026-12-29"]);
    expect(transition(ready, { type: "PLAN_FAIL", reason: "down" })).toBe(ready); // a failed refresh changes nothing
  });
});

describe("Change on an answer", () => {
  const closest: IntakeFacts = { isBusiness: true, state: "TS", products: [], pending: [{ name: "Oversized T-shirts", choices: [{ hs6: "610910", label: "Of cotton", under: "" }, { hs6: "610990", label: "Of other textile materials", under: "" }] }] };
  const atClosest = () => run([{ type: "SEND", text: "We make oversized T-shirts in Telangana" }, { type: "INTAKE_OK", facts: closest }], home());

  test("the state can be changed while 'which is closest' is open, and the question comes back after", () => {
    const f = atClosest();
    expect(f.at).toBe("asking");
    expect(asks(f.ctx)).toBe("closest");
    const editing = transition(f, { type: "EDIT", question: "state" });
    expect(asks(editing.ctx)).toBe("state");
    const set = transition(editing, { type: "SET_STATE", state: "KL" });
    expect(set.at).toBe("asking");
    expect(set.ctx.draft.state).toBe("KL");
    expect(asks(set.ctx)).toBe("closest");
  });

  test("the product can be changed without losing the other answers, or kept", () => {
    const f = run([{ type: "PICK", product: tshirt }, { type: "SET_STATE", state: "TN" }, { type: "EDIT", question: "product" }], home());
    expect(f.at).toBe("asking");
    expect(asks(f.ctx)).toBe("product");
    expect(f.ctx.draft.products).toEqual([tshirt]); // still there until replaced
    expect(asks(transition(f, { type: "EDIT", question: null }).ctx)).toBe("exports");
    const picked = transition(f, { type: "PICK", product: shrimp });
    expect(picked.at).toBe("asking");
    expect(picked.ctx.draft.products).toEqual([shrimp]);
    expect(picked.ctx.draft.state).toBe("TN");
    expect(asks(picked.ctx)).toBe("exports");
    expect(transition(f, { type: "SEND", text: "we make brass lamps" }).at).toBe("sending");
  });

  test("a product reopened during 'which is closest' replaces the open choice", () => {
    const f = run([{ type: "EDIT", question: "product" }, { type: "PICK", product: shrimp }], atClosest());
    expect(f.ctx.draft.pending).toEqual([]);
    expect(f.ctx.draft.products).toEqual([shrimp]);
    expect(f.ctx.draft.state).toBe("TS");
  });
});
