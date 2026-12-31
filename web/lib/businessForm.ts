// Reads the legal form of a business out of its PAN or GST number, in the browser.
// Pure: no network and no storage. The number itself is never kept; only the form read from it is.
//
// A PAN is ten characters, AAAAA9999A. Its fourth character says what kind of holder it is.
// A GST number (GSTIN) is fifteen: two digits for the state, the PAN, one character for the
// registration's number within that state, "Z", and a check character.

/** The forms a business owner can pick. */
export type Form = "proprietorship" | "partnership" | "llp" | "private_limited" | "opc" | "public_limited" | "huf" | "other";
export const FORMS: readonly Form[] = ["proprietorship", "partnership", "llp", "private_limited", "opc", "public_limited", "huf", "other"];

/** What the fourth character of a PAN can tell. It cannot tell a partnership from an LLP, or the three kinds of company apart. */
export type Holder = "person" | "firm" | "company" | "huf" | "other";

const HOLDER: Record<string, Holder> = {
  P: "person", // an individual: a sole proprietor uses their own PAN
  F: "firm", // partnership firm or LLP
  C: "company", // private limited, one person company or public limited
  H: "huf", // Hindu Undivided Family
  A: "other", // association of persons
  B: "other", // body of individuals
  T: "other", // trust
  L: "other", // local authority
  J: "other", // artificial juridical person
  G: "other", // government
};

/** The forms that fit each kind of holder. One entry means the form is settled. */
export const FITS: Record<Holder, readonly Form[]> = {
  person: ["proprietorship"],
  firm: ["partnership", "llp"],
  company: ["private_limited", "opc", "public_limited"],
  huf: ["huf"],
  other: ["other"],
};

const PAN = /^[A-Z]{3}[ABCFGHJLPT][A-Z]\d{4}[A-Z]$/;
const GSTIN = /^\d{2}[A-Z]{3}[ABCFGHJLPT][A-Z]\d{4}[A-Z][1-9A-Z]Z[0-9A-Z]$/;
const DIGITS = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ";

/** The check character of a GST number, from its first fourteen characters. */
export function gstCheck(first14: string): string {
  let sum = 0;
  for (let i = 0; i < 14; i++) {
    const v = DIGITS.indexOf(first14[i]) * (i % 2 === 0 ? 1 : 2);
    sum += Math.floor(v / 36) + (v % 36);
  }
  return DIGITS[(36 - (sum % 36)) % 36];
}

export type Read =
  | { ok: true; from: "pan" | "gst"; holder: Holder; fits: readonly Form[] }
  | { ok: false; why: "empty" | "shape" | "check" };

/** Reads a typed PAN or GST number. Spaces, dashes and lower case are forgiven. */
export function readNumber(typed: string): Read {
  const s = typed.toUpperCase().replace(/[\s-]/g, "");
  if (!s) return { ok: false, why: "empty" };
  if (s.length === 10 && PAN.test(s)) {
    const holder = HOLDER[s[3]];
    return { ok: true, from: "pan", holder, fits: FITS[holder] };
  }
  if (s.length === 15 && GSTIN.test(s)) {
    if (gstCheck(s.slice(0, 14)) !== s[14]) return { ok: false, why: "check" };
    const holder = HOLDER[s[5]];
    return { ok: true, from: "gst", holder, fits: FITS[holder] };
  }
  return { ok: false, why: "shape" };
}

/** Words an owner may type for a form that its label does not carry. Matched as typed, in lower case. */
const WORDS: Record<Form, string> = {
  proprietorship: "sole proprietor proprietorship prop individual single owner self",
  partnership: "partner partners partnership firm deed",
  llp: "llp limited liability partnership partner partners",
  private_limited: "pvt ltd private limited company",
  opc: "opc one person company single",
  public_limited: "public limited ltd company listed",
  huf: "huf hindu undivided family karta",
  other: "trust society co-operative cooperative coop association ngo section 8 club",
};

/** The forms whose label or common words carry every word of what was typed. Nothing typed: all of them. */
export function searchForms(typed: string, labels: Record<Form, string>): Form[] {
  const words = typed.toLowerCase().split(/[\s,.()]+/).filter(Boolean);
  return FORMS.filter((f) => {
    const hay = `${labels[f]} ${WORDS[f]}`.toLowerCase();
    return words.every((w) => hay.includes(w));
  });
}
