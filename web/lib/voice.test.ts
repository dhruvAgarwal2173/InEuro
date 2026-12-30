import { describe, expect, test } from "bun:test";
import { GUARDS, TRANSITIONS, asks, effect, initial, shareQuery, transition, type At, type Event, type Flow, type IntakeFacts, type Query } from "./flow";
import type { Saved } from "./profile";

const none: Saved = { products: [], done: {} };
const mine: Saved = { stage: "not_exporting", state: "TN", products: [{ name: "T-shirts of cotton", hs6: "610910" }], done: { "dgft-account": "2026-12-29" }, plan: { asOf: "2026-12-28", actions: ["dgft-account"] } };
const cctv = { name: "CCTV cameras", hs6: "852589", code: "85258900" };
const run = (events: Event[], from: Flow = initial) => events.reduce(transition, from);
const home = (saved: Saved = none, query: Query = {}) => run([{ type: "INIT", page: "home", lang: "en", saved, query, on: "2026-12-31" }]);
const facts = (over: Partial<IntakeFacts> = {}): IntakeFacts => ({ isBusiness: true, products: [cctv], pending: [], ...over });
const heard = (text: string, spokenIn = "hi-IN"): Event => ({ type: "HEARD", text, spokenIn });
const rowOf = (from: Flow, event: Event) => TRANSITIONS.find((r) => r.from === from.at && r.on === event.type && r.guard.split(" & ").every((g) => GUARDS[g as keyof typeof GUARDS](from.ctx, event)))?.id;
const towels: IntakeFacts["pending"] = [{ name: "towels", choices: [{ hs6: "630260", label: "Terry towels", under: "Bed linen" }, { hs6: "630491", label: "Other", under: "Furnishing" }] }];

// the path every other test starts from: mic, a sentence, the intake answer
const spoke = (f: IntakeFacts = facts(), saved: Saved = none) => run([{ type: "MIC" }, { type: "CLIP" }, heard("मैं सीसीटीवी कैमरा बनाता हूँ"), { type: "INTAKE_OK", facts: f }], home(saved));

describe("rows 36 to 62 fire", () => {
  const sendingByVoice = run([{ type: "MIC" }, { type: "CLIP" }, heard("I make CCTV cameras", "en-IN")], home());
  const listeningAtStart = run([{ type: "MIC" }], home());
  const writingAtStart = run([{ type: "CLIP" }], listeningAtStart);
  const askState = spoke(); // listening for the state
  const writeState = run([{ type: "CLIP" }], askState);
  const askExports = run([{ type: "CLIP" }, heard("तेलंगाना")], askState);
  const writeExports = run([{ type: "CLIP" }], askExports);
  const typedAsking = run([{ type: "PICK", product: cctv }, { type: "SET_STATE", state: "TS" }], home());
  // a returning visitor who speaks a new product: every answer is in, so the facts are shown with "Show my plan"
  const allIn = spoke(facts(), mine);
  const sayStateAgain = run([{ type: "EDIT", question: "state" }, { type: "MIC" }, { type: "CLIP" }], allIn);
  const sayExportsAgain = run([{ type: "EDIT", question: "exports" }, { type: "MIC" }, { type: "CLIP" }], allIn);
  const sayStateLast = run([{ type: "CLOSE" }, { type: "SET_EXPORTS", exports: false }, { type: "MIC" }, { type: "CLIP" }], askState);
  const sayExportsWithStateOpen = run([{ type: "CLOSE" }, { type: "SET_EXPORTS", exports: true }, { type: "EDIT", question: "exports" }, { type: "MIC" }, { type: "CLIP" }], askState);
  const unheardAtStart = run([{ type: "QUIET" }], listeningAtStart);
  const unheardAsking = run([{ type: "QUIET" }], askState);
  const offAtStart = run([{ type: "MIC_OFF" }], listeningAtStart);
  const offAsking = run([{ type: "CLOSE" }, { type: "MIC" }, { type: "MIC_OFF" }], askState);
  const cases: [number, Flow, Event, At][] = [
    [36, sendingByVoice, { type: "INTAKE_OK", facts: facts() }, "listening"],
    [37, sendingByVoice, { type: "INTAKE_OK", facts: facts({ state: "TS", exports: true }) }, "to_plan"],
    [38, home(), { type: "MIC" }, "listening"],
    [39, run([{ type: "CLOSE" }], askState), { type: "MIC" }, "listening"],
    [40, typedAsking, { type: "EDIT", question: "state" }, "asking"],
    [41, listeningAtStart, { type: "CLIP" }, "transcribing"],
    [42, askState, { type: "QUIET" }, "unheard"],
    [43, listeningAtStart, { type: "MIC_OFF" }, "mic_off"],
    [44, askState, { type: "CLOSE" }, "asking"],
    [45, listeningAtStart, { type: "CLOSE" }, "start"],
    [46, writeState, heard(" "), "unheard"],
    [47, sayStateLast, heard("Telangana", "en-IN"), "to_plan"],
    [48, writeState, heard("तेलंगाना"), "listening"],
    [49, sayStateAgain, heard("Kerala", "en-IN"), "asking"],
    [50, writeExports, heard("हाँ"), "to_plan"],
    [51, sayExportsWithStateOpen, heard("नहीं"), "listening"],
    [52, sayExportsAgain, heard("हाँ"), "asking"],
    [53, writeState, heard("पता नहीं"), "unheard"],
    [54, writingAtStart, heard("I make CCTV cameras", "en-IN"), "sending"],
    [55, writeState, { type: "VOICE_FAIL" }, "unheard"],
    [56, writeState, { type: "CLOSE" }, "asking"],
    [57, writingAtStart, { type: "CLOSE" }, "start"],
    [58, unheardAsking, { type: "MIC" }, "listening"],
    [59, unheardAsking, { type: "CLOSE" }, "asking"],
    [60, unheardAtStart, { type: "CLOSE" }, "start"],
    [61, offAsking, { type: "CLOSE" }, "asking"],
    [62, offAtStart, { type: "CLOSE" }, "start"],
  ];
  test("the cases cover rows 36 to 62", () => expect(cases.map((c) => c[0])).toEqual(TRANSITIONS.filter((r) => r.id > 35 && r.id < 63).map((r) => r.id)));
  for (const [id, from, event, to] of cases)
    test(`row ${id}: ${from.at} + ${event.type} -> ${to}`, () => {
      expect(from.at).toBe(TRANSITIONS.find((r) => r.id === id)!.from);
      expect(rowOf(from, event)).toBe(id);
      expect(transition(from, event).at).toBe(to);
    });
});

describe("a conversation started with the microphone", () => {
  test("product, then two spoken follow-ups, opens the plan with no tap after the first", () => {
    const a = spoke();
    expect([a.at, a.ctx.voice, a.ctx.auto, asks(a.ctx)]).toEqual(["listening", true, true, "state"]);
    expect(effect(a)).toEqual({ type: "listen", ask: "state", auto: true, maxMs: 10000 });
    const b = run([{ type: "CLIP" }, heard("तेलंगाना")], a);
    expect([b.at, b.ctx.draft.state, asks(b.ctx)]).toEqual(["listening", "TS", "exports"]);
    const c = run([{ type: "CLIP" }, heard("हाँ")], b);
    expect(c.at).toBe("to_plan");
    expect(c.ctx.saved).toMatchObject({ stage: "exporting", state: "TS", products: [cctv] });
    expect(effect(c)).toEqual({ type: "goto", path: "plan/" });
    expect(shareQuery(c.ctx.draft)).toBe("code=85258900&stage=exporting&state=TS");
    expect(c.ctx.unchecked).toBe(true); // the last answer was heard, not tapped: the plan says what was understood
    expect(b.ctx.unchecked).toBe(false);
    expect(c.ctx.turns.map((t) => [t.asked, t.ok])).toEqual([["product", true], ["state", true], ["exports", true]]);
  });

  test("everything in one sentence: the plan opens with no further tap, and nothing more is listened for", () => {
    const a = spoke(facts({ state: "TS", exports: true }));
    expect([a.at, a.ctx.unchecked, effect(a)]).toEqual(["to_plan", true, { type: "goto", path: "plan/" }]);
    expect(a.ctx.saved).toMatchObject({ stage: "exporting", state: "TS", products: [cctv] });
    expect(a.ctx.turns.map((t) => [t.asked, t.ok])).toEqual([["product", true]]);
  });

  test("the last check is a tap, never a listen", () => {
    // a returning visitor: the new product with the remembered answers, "Is this right?" and "Show my plan"
    const a = spoke(facts(), mine);
    expect([a.at, asks(a.ctx), a.ctx.auto, effect(a)]).toEqual(["asking", "confirm", false, null]);
    expect(transition(a, { type: "MIC" })).toBe(a); // there is no mic button on the last check
    expect(a.ctx.saved).toBe(mine); // nothing is replaced until the person agrees
    expect(transition(a, { type: "GO" }).at).toBe("to_plan");
    // a fact reopened with Change can be said again, and then the facts are shown again, with no listen
    const b = run([{ type: "EDIT", question: "state" }, { type: "MIC" }, { type: "CLIP" }, heard("Kerala", "en-IN")], a);
    expect([b.at, b.ctx.draft.state, asks(b.ctx), b.ctx.auto, effect(b)]).toEqual(["asking", "KL", "confirm", false, null]);
  });

  test("an answer the code cannot read is never guessed: the choices are shown and the mic waits for a tap", () => {
    const a = run([{ type: "CLIP" }, heard("मेरा काम दिल्ली और हरियाणा दोनों में है")], spoke());
    expect([a.at, a.ctx.problem, a.ctx.draft.stateAnswered, effect(a)]).toEqual(["unheard", "not_matched", false, null]);
    expect(a.ctx.turns.at(-1)).toMatchObject({ asked: "state", ok: false });
    // a tap on a choice works from here, and the next question is then asked without the microphone
    const b = transition(a, { type: "SET_STATE", state: "DL" });
    expect([b.at, b.ctx.problem, b.ctx.draft.state, effect(b)]).toEqual(["asking", null, "DL", null]);
    // so does one more try by voice
    expect(transition(a, { type: "MIC" }).at).toBe("listening");
  });

  test("an ordinary word with a place's sounds, or a question said back, sets nothing and never opens the microphone again", () => {
    // each of these was read as a state before the review of 29 Dec 2026
    for (const [said, lang] of [["we work daily", "en-IN"], ["no delay", "en-IN"], ["speak up", "en-IN"], ["funding", "en-IN"], ["temporary", "en-IN"], ["अगर बाद में बताऊँ", "hi-IN"], ["आप बताइए", "hi-IN"], ["बैंगलोर और कोलकाता", "hi-IN"]] as const) {
      const a = run([{ type: "CLIP" }, heard(said, lang)], spoke());
      expect([said, a.at, a.ctx.problem, a.ctx.draft.state, a.ctx.draft.stateAnswered, a.ctx.auto, effect(a)]).toEqual([said, "unheard", "not_matched", undefined, false, false, null]);
    }
    // and these as an answer to "Do you already sell to customers outside India?"
    const atExports = run([{ type: "CLIP" }, heard("Telangana", "en-IN")], spoke());
    for (const [said, lang] of [["Do you already sell to customers outside India?", "en-IN"], ["ऑर्डर आते हैं", "hi-IN"], ["दुबई या नेपाल", "hi-IN"], ["not sure", "en-IN"]] as const) {
      const a = run([{ type: "CLIP" }, heard(said, lang)], atExports);
      expect([said, a.at, a.ctx.problem, a.ctx.draft.stage, a.ctx.auto, effect(a)]).toEqual([said, "unheard", "not_matched", undefined, false, null]);
    }
  });

  test("a spoken answer answers only the question on screen", () => {
    // "haan, Gujarat" to the state question sets the state and does not count as "yes, I export"
    const a = run([{ type: "CLIP" }, heard("हाँ गुजरात")], spoke());
    expect([a.at, a.ctx.draft.state, a.ctx.draft.stage, asks(a.ctx)]).toEqual(["listening", "GJ", undefined, "exports"]);
    // a state name to the exports question is not an answer to it
    expect(run([{ type: "CLIP" }, heard("तमिलनाडु")], a).ctx.problem).toBe("not_matched");
  });

  test("an unclear product is asked by tap only", () => {
    const a = spoke(facts({ products: [], pending: towels }));
    expect([a.at, asks(a.ctx), GUARDS.canSpeak(a.ctx, { type: "MIC" })]).toEqual(["asking", "closest", false]);
    expect(transition(a, { type: "MIC" })).toBe(a);
    const b = transition(a, { type: "CHOOSE", choice: 0 });
    expect([b.at, asks(b.ctx), effect(b)]).toEqual(["asking", "state", null]); // quiet after a tap, but the mic button works
    expect(transition(b, { type: "MIC" }).at).toBe("listening");
  });

  test("a tap while the microphone is open closes it and counts", () => {
    const a = spoke();
    const b = transition(a, { type: "SET_STATE", state: "TS" });
    expect([b.at, b.ctx.draft.state, b.ctx.auto]).toEqual(["asking", "TS", false]);
    const c = transition(run([{ type: "CLIP" }], a), { type: "SKIP_STATE" });
    expect([c.at, c.ctx.draft.stateAnswered]).toEqual(["asking", true]);
    // an answer that arrives late, after the person tapped, changes nothing
    expect(transition(b, heard("गुजरात"))).toBe(b);
    expect(transition(b, { type: "CLIP" })).toBe(b);
    expect(transition(b, { type: "QUIET" })).toBe(b);
  });

  test("no microphone: the same question with its choices, and nothing more is listened for", () => {
    const a = run([{ type: "MIC" }, { type: "MIC_OFF" }], home());
    expect([a.at, a.ctx.voice, a.ctx.problem]).toEqual(["mic_off", false, "mic_off"]);
    const b = transition(a, { type: "PICK", product: cctv });
    expect([b.at, b.ctx.problem, effect(b)]).toEqual(["asking", null, null]);
    expect(transition(b, { type: "MIC" })).toBe(b);
    // at the box the mic button still works, for someone who has now allowed the microphone
    expect(transition(a, { type: "MIC" }).at).toBe("listening");
    // refused beside a question: the question and its choices stay, and the mic is not offered again
    const c = run([{ type: "CLOSE" }, { type: "MIC" }, { type: "MIC_OFF" }], spoke());
    expect([c.at, c.ctx.voice, c.ctx.problem, asks(c.ctx)]).toEqual(["mic_off", false, "mic_off", "state"]);
    const d = transition(c, { type: "SET_STATE", state: "TS" });
    expect([d.at, d.ctx.problem, effect(d)]).toEqual(["asking", null, null]);
    expect(transition(d, { type: "MIC" })).toBe(d);
  });

  test("the mic button cannot be tapped twice: a second MIC while listening or writing down changes nothing", () => {
    const a = spoke();
    expect(transition(a, { type: "MIC" })).toBe(a);
    const b = run([{ type: "CLIP" }], a);
    expect(transition(b, { type: "MIC" })).toBe(b);
  });

  test("nothing heard, or the speech service down, on the first sentence: back at the box", () => {
    const quietRoom = run([{ type: "MIC" }, { type: "QUIET" }], home());
    expect([quietRoom.at, quietRoom.ctx.problem, effect(quietRoom)]).toEqual(["unheard", "not_heard", null]);
    const typed = transition(quietRoom, { type: "SEND", text: "cotton towels" });
    expect([typed.at, typed.ctx.voice, typed.ctx.problem]).toEqual(["sending", false, null]);
    const down = run([{ type: "MIC" }, { type: "CLIP" }, { type: "VOICE_FAIL" }], home());
    expect([down.at, down.ctx.problem]).toEqual(["unheard", "voice_down"]);
    // the API's 402: the same row, and the message says whose allowance is used up. Nothing opens by itself.
    const used = run([{ type: "MIC" }, { type: "CLIP" }, { type: "VOICE_FAIL", spent: "visitor" }], home());
    expect([used.at, used.ctx.problem, used.ctx.auto]).toEqual(["unheard", "spent_visitor", false]);
    expect(effect(used)).toBeNull();
    expect(run([{ type: "CLOSE" }], used).ctx.problem).toBeNull();
    const pickedAfter = run([{ type: "PICK", product: { name: "T-shirts of cotton", hs6: "610910" } }], used); // typing a product still works
    expect([pickedAfter.at, pickedAfter.ctx.problem]).toEqual(["asking", null]);
  });

  test("the intake could not use the sentence: back at the box, nothing listened for", () => {
    for (const f of [facts({ isBusiness: false, products: [] }), facts({ products: [] })]) {
      const a = spoke(f);
      expect([a.at, effect(a)]).toEqual(["start", null]);
    }
    const down = run([{ type: "MIC" }, { type: "CLIP" }, heard("I make towels", "en-IN"), { type: "INTAKE_FAIL" }], home());
    expect([down.at, down.ctx.problem]).toEqual(["start", "intake_down"]);
  });

  test("Change beside the product goes back to the box and keeps the conversation by voice", () => {
    const a = run([{ type: "BACK" }], spoke());
    expect([a.at, a.ctx.voice, a.ctx.draft.products]).toEqual(["start", true, []]);
    expect(transition(a, { type: "MIC" }).at).toBe("listening");
  });
});

describe("typing never starts the microphone", () => {
  test("a typed sentence gets the tap questions", () => {
    const a = run([{ type: "SEND", text: "I make CCTV cameras" }, { type: "INTAKE_OK", facts: facts() }], home());
    expect([a.at, a.ctx.voice, effect(a)]).toEqual(["asking", false, null]);
    expect(transition(a, { type: "MIC" })).toBe(a);
  });
  test("picking after a spoken try turns the conversation off", () => {
    const a = run([{ type: "MIC" }, { type: "QUIET" }, { type: "PICK", product: cctv }], home());
    expect([a.at, a.ctx.voice, a.ctx.turns]).toEqual(["asking", false, []]);
  });
});

describe("already answered: do not ask", () => {
  test("only the open question is on screen, one at a time", () => {
    const a = run([{ type: "SEND", text: "I make CCTV cameras in Hyderabad" }, { type: "INTAKE_OK", facts: facts({ state: "TS" }) }], home());
    expect(asks(a.ctx)).toBe("exports");
    expect(transition(a, { type: "SET_EXPORTS", exports: true }).at).toBe("to_plan");
  });
  test("all three known from one typed sentence: the plan, with no form and no tap", () => {
    const a = run([{ type: "SEND", text: "CCTV cameras, Hyderabad, already exporting" }, { type: "INTAKE_OK", facts: facts({ state: "TS", exports: true }) }], home());
    expect([a.at, a.ctx.unchecked]).toEqual(["to_plan", true]);
  });
  test("Change on one answer opens that question only, and the answer closes it again", () => {
    // "Change" on the plan: the three facts, each with Change
    const a = home({ ...mine, state: "TS", stage: "exporting" }, { change: "1" });
    expect([a.at, asks(a.ctx)]).toEqual(["asking", "confirm"]);
    const b = transition(a, { type: "EDIT", question: "state" });
    expect(asks(b.ctx)).toBe("state");
    const c = transition(b, { type: "SET_STATE", state: "AP" });
    expect([c.at, asks(c.ctx), c.ctx.draft.state]).toEqual(["asking", "confirm", "AP"]);
    expect(asks(transition(b, { type: "EDIT", question: null }).ctx)).toBe("confirm");
    // an answer that was never given cannot be "changed"
    const open = run([{ type: "PICK", product: cctv }], home());
    expect(transition(open, { type: "EDIT", question: "exports" })).toBe(open);
  });
});

describe("the microphone never loops", () => {
  // Every state the machine can reach, using every event the hook can send by itself and a fixed set of taps.
  const hook: Event[] = [
    { type: "CLIP" }, { type: "QUIET" }, { type: "MIC_OFF" }, { type: "VOICE_FAIL" }, { type: "CLOSE" }, { type: "INTAKE_FAIL" },
    heard("तेलंगाना"), heard("हाँ"), heard("नहीं"), heard("कुछ और बात"), heard(""), heard("I make CCTV cameras", "en-IN"),
    { type: "INTAKE_OK", facts: facts() }, { type: "INTAKE_OK", facts: facts({ state: "TS" }) }, { type: "INTAKE_OK", facts: facts({ state: "TS", exports: false }) },
    { type: "INTAKE_OK", facts: facts({ products: [], pending: towels }) }, { type: "INTAKE_OK", facts: facts({ products: [] }) }, { type: "INTAKE_OK", facts: facts({ isBusiness: false, products: [] }) },
  ];
  const taps: Event[] = [
    { type: "MIC" }, { type: "PICK", product: cctv }, { type: "SEND", text: "I make towels" }, { type: "NO_BUSINESS" }, { type: "CHOOSE", choice: 0 }, { type: "CHOOSE", choice: null },
    { type: "SET_STATE", state: "TS" }, { type: "SKIP_STATE" }, { type: "SET_EXPORTS", exports: true }, { type: "BACK" }, { type: "EDIT", question: "state" }, { type: "EDIT", question: "exports" }, { type: "EDIT", question: null },
  ];
  const key = (f: Flow) => JSON.stringify([f.at, f.ctx.draft, f.ctx.voice, f.ctx.auto, f.ctx.editing, f.ctx.problem]);
  const reach = () => {
    const seen = new Map<string, Flow>();
    const todo = [home()];
    while (todo.length) {
      const f = todo.pop()!;
      if (seen.has(key(f))) continue;
      seen.set(key(f), f);
      for (const e of [...hook, ...taps]) {
        const n = transition(f, e);
        if (n !== f && n.at !== "to_plan") todo.push({ ...n, ctx: { ...n.ctx, turns: [], text: "" } });
      }
    }
    return [...seen.values()];
  };
  const all = reach();

  test("the reachable states were explored", () => {
    expect(all.length).toBeGreaterThan(50);
    expect(new Set(all.map((f) => f.at))).toEqual(new Set(["start", "sending", "asking", "listening", "transcribing", "unheard", "mic_off"]));
  });

  test("with no tap, the microphone opens at most twice more, then the machine waits", () => {
    // the longest run of microphone openings that hook events alone can cause from any reachable state
    const memo = new Map<string, number>();
    const opens = (f: Flow, path: Set<string>): number => {
      const k = key(f);
      if (memo.has(k)) return memo.get(k)!;
      if (path.has(k)) throw new Error("a loop with no tap in it: " + k);
      path.add(k);
      let most = 0;
      for (const e of hook) {
        const n = transition(f, e);
        if (n === f || n.at === "to_plan") continue;
        const next = { ...n, ctx: { ...n.ctx, turns: [], text: "" } };
        most = Math.max(most, (next.at === "listening" && f.at !== "listening" ? 1 : 0) + opens(next, path));
      }
      path.delete(k);
      memo.set(k, most);
      return most;
    };
    const worst = Math.max(...all.map((f) => opens(f, new Set())));
    expect(worst).toBe(2); // the state question, then the export question
  });

  test("the microphone opens by itself only after an answer was understood", () => {
    for (const f of all)
      for (const e of [...hook, ...taps]) {
        const n = transition(f, e);
        if (n === f || n.at !== "listening") continue;
        const by = rowOf(f, e);
        if (n.ctx.auto) expect([36, 48, 51]).toContain(by!);
        else expect(e.type).toBe("MIC");
      }
  });

  test("unheard and mic_off start nothing: no request, no recording", () => {
    for (const f of all) if (f.at === "unheard" || f.at === "mic_off" || f.at === "asking" || f.at === "start") expect(effect(f)).toBeNull();
  });

  test("what was heard never reaches what is saved", () => {
    const a = run([{ type: "CLIP" }, heard("हाँ")], run([{ type: "CLIP" }, heard("तेलंगाना PAN ABCDE1234F")], spoke()));
    expect(a.at).toBe("to_plan");
    expect(JSON.stringify(a.ctx.saved)).not.toMatch(/ABCDE|तेलंगाना|सीसीटीवी/);
    expect(Object.keys(a.ctx.saved).sort()).toEqual(["done", "products", "stage", "state"]);
  });
});
