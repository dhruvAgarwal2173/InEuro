import { describe, expect, test } from "bun:test";
import { FITS, FORMS, gstCheck, readNumber, searchForms } from "./businessForm";
import en from "../dictionaries/en";

describe("reading the legal form from a PAN", () => {
  test("the fourth character decides", () => {
    expect(readNumber("ABCPK1234L")).toEqual({ ok: true, from: "pan", holder: "person", fits: ["proprietorship"] });
    expect(readNumber("ABCFK1234L")).toEqual({ ok: true, from: "pan", holder: "firm", fits: ["partnership", "llp"] });
    expect(readNumber("ABCCK1234L")).toEqual({ ok: true, from: "pan", holder: "company", fits: ["private_limited", "opc", "public_limited"] });
    expect(readNumber("ABCHK1234L")).toEqual({ ok: true, from: "pan", holder: "huf", fits: ["huf"] });
    for (const c of "ABTLJG") expect(readNumber(`ABC${c}K1234L`)).toMatchObject({ ok: true, holder: "other" });
  });
  test("spaces, dashes and lower case are forgiven", () => {
    expect(readNumber(" abcp-k1234 l ")).toMatchObject({ ok: true, holder: "person" });
  });
  test("a fourth character that no PAN has is refused", () => {
    for (const c of "DEIKMNOQRSUVWXYZ") expect(readNumber(`ABC${c}K1234L`)).toEqual({ ok: false, why: "shape" });
  });
  test("wrong shapes are refused", () => {
    expect(readNumber("")).toEqual({ ok: false, why: "empty" });
    expect(readNumber("   ")).toEqual({ ok: false, why: "empty" });
    for (const s of ["ABCPK1234", "ABCPK12345", "1BCPK1234L", "ABCPK1234LL", "0123456789", "hello"]) expect(readNumber(s)).toEqual({ ok: false, why: "shape" });
  });
});

describe("reading the legal form from a GST number", () => {
  // sample numbers printed in public guides to the GSTIN format
  test("the sixth character (the PAN's fourth) decides", () => {
    expect(readNumber("27AAPFU0939F1ZV")).toEqual({ ok: true, from: "gst", holder: "firm", fits: ["partnership", "llp"] });
    expect(readNumber("29AAGCB7383J1Z4")).toEqual({ ok: true, from: "gst", holder: "company", fits: ["private_limited", "opc", "public_limited"] });
    expect(readNumber("07AAGFF2194N1Z1")).toMatchObject({ ok: true, holder: "firm" });
  });
  test("a proprietor's GST number carries the owner's own PAN", () => {
    const first = "24ABCPK1234L1Z";
    expect(readNumber(first + gstCheck(first))).toEqual({ ok: true, from: "gst", holder: "person", fits: ["proprietorship"] });
  });
  test("one mistyped character fails the check", () => {
    expect(readNumber("27AAPFU0939F1ZW")).toEqual({ ok: false, why: "check" });
    expect(readNumber("27AAPFU0938F1ZV")).toEqual({ ok: false, why: "check" });
    expect(readNumber("28AAPFU0939F1ZV")).toEqual({ ok: false, why: "check" });
  });
  test("wrong shapes are refused", () => {
    for (const s of ["27AAPFU0939F1YV", "27AAPFU0939F0ZV", "AAAAPFU0939F1ZV", "27AAPFU0939F1Z", "27AAPDU0939F1ZV"]) expect(readNumber(s)).toEqual({ ok: false, why: "shape" });
  });
});

test("every form can be reached from some holder, once", () => {
  const all = Object.values(FITS).flat();
  expect([...all].sort()).toEqual([...FORMS].sort());
});

describe("searching the list of forms", () => {
  const find = (q: string) => searchForms(q, en.form.forms);
  test("nothing typed lists every form", () => {
    expect(find("")).toEqual([...FORMS]);
    expect(find("   ")).toEqual([...FORMS]);
  });
  test("common words reach the form", () => {
    expect(find("pvt")).toEqual(["private_limited"]);
    expect(find("Private")).toEqual(["private_limited"]);
    expect(find("pvt ltd")).toEqual(["private_limited"]);
    expect(find("proprietor")).toEqual(["proprietorship"]);
    expect(find("SOLE")).toEqual(["proprietorship"]);
    expect(find("partner")).toEqual(["partnership", "llp"]);
    expect(find("llp")).toEqual(["llp"]);
    expect(find("opc")).toEqual(["opc"]);
    expect(find("one person")).toEqual(["opc"]);
    expect(find("public")).toEqual(["public_limited"]);
    expect(find("huf")).toEqual(["huf"]);
    for (const q of ["trust", "society", "co-operative", "cooperative"]) expect(find(q)).toEqual(["other"]);
  });
  test("a word that fits nothing gives an empty list", () => {
    expect(find("zzz")).toEqual([]);
    expect(find("pvt huf")).toEqual([]);
  });
});
