import { expect, test } from "bun:test";
import { cleanPlan } from "./planApi";
import { migrate } from "./profile";

test("a plan answer keeps only well-formed licences and notices", () => {
  const p = cleanPlan({
    as_of: "2026-12-28",
    licences: [{ id: "fssai", need: "law", hs6: ["090411", "9", 7] }, { id: "Bad Id", need: "law", hs6: [] }, { id: "x", need: "must", hs6: [] }, null],
    notices: [
      { number: "47", date: "2026-11-09", title: "Amendment in Export Policy", url: "https://content.dgft.gov.in/a.pdf", hs6: ["100630"] },
      { number: "1", date: "9 Nov", title: "bad date", url: "https://content.dgft.gov.in/a.pdf", hs6: [] },
      { number: "2", date: "2026-11-09", title: "not https", url: "javascript:alert(1)", hs6: [] },
      { number: "3", date: "2026-11-09", title: "", url: "https://content.dgft.gov.in/a.pdf", hs6: [] },
    ],
  })!;
  expect(p.licences).toEqual([{ id: "fssai", need: "law", hs6: ["090411"], some: [] }]);
  expect(p.notices).toEqual([{ number: "47", date: "2026-11-09", title: "Amendment in Export Policy", url: "https://content.dgft.gov.in/a.pdf", hs6: ["100630"] }]);
});

test("an older plan answer without the two lists still reads, and is not taken to mean that nothing is needed", () => {
  const p = cleanPlan({ as_of: "2026-12-28" })!;
  expect(p.licences).toBeNull();
  expect(cleanPlan({ as_of: "2026-12-28", licences: [] })!.licences).toEqual([]);
  expect(p.notices).toEqual([]);
});

test("the saved profile keeps the legal form, turns licences in hand into ticks, and keeps nothing malformed", () => {
  const p = migrate({ v: 2, products: [], done: {}, form: "llp", held: { fssai: "2026-12-31", "Bad Id": "2026-12-31", eic: "yesterday" } });
  expect(p.form).toBe("llp");
  expect(p.done).toEqual({ fssai: "2026-12-31" });
  expect(migrate({ v: 2, products: [], done: {}, form: "empire", held: [] })).toEqual({ v: 2, products: [], done: {} });
});

test("a notice keeps what it decided only when the sentence and a known status come together", () => {
  const n = { number: "04/2026-27", date: "2026-04-06", title: "Amendment in Export Policy of Wood Pellets", url: "https://content.dgft.gov.in/x.pdf", hs6: ["440131"] };
  const got = cleanPlan({ as_of: "2026-12-31", notices: [{ ...n, says: " Wood pellets need an export authorisation. ", status: "restricted" }, { ...n, number: "2", says: "A sentence with no status." }, { ...n, number: "3", says: "A status nobody knows.", status: "banned" }, { ...n, number: "4", status: "free" }, { ...n, number: "5", says: "x".repeat(321), status: "free" }] })!.notices;
  expect(got[0]).toEqual({ ...n, says: "Wood pellets need an export authorisation.", status: "restricted" });
  for (const other of got.slice(1)) expect("says" in other || "status" in other).toBe(false);
  expect(got).toHaveLength(5);
});
