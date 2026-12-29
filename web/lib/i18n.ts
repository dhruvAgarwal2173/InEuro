import type { Dictionary } from "@/dictionaries/en";
import en from "@/dictionaries/en";
import as from "@/dictionaries/as.json";
import bn from "@/dictionaries/bn.json";
import gu from "@/dictionaries/gu.json";
import hi from "@/dictionaries/hi.json";
import kn from "@/dictionaries/kn.json";
import ml from "@/dictionaries/ml.json";
import mr from "@/dictionaries/mr.json";
import od from "@/dictionaries/od.json";
import pa from "@/dictionaries/pa.json";
import ta from "@/dictionaries/ta.json";
import te from "@/dictionaries/te.json";

// Server-side only: importing this from a client component would ship every language to the browser.
//
// English is written by hand in dictionaries/en.ts. The other files are written by
// `make translate` (scripts/translate-ui.ts); corrections go in dictionaries/translations.json.
// Adding a language: add its code to TARGETS in that script, run it, and add the file here.
type GlossaryText = Record<string, { name: string; what: string; get: string; links: string[] }>;
const translated = { hi, bn, ta, te, kn, ml, mr, gu, pa, od, as } as unknown as Record<string, Dictionary & { glossary?: GlossaryText }>;

// A sentence added to en.ts that has not been translated yet is shown in English, not left blank.
function over(base: unknown, own: unknown): unknown {
  if (own === undefined || own === null) return base;
  if (Array.isArray(base)) return Array.isArray(own) ? base.map((b, i) => over(b, own[i])) : base;
  if (base && typeof base === "object") {
    const o = own && typeof own === "object" ? (own as Record<string, unknown>) : {};
    const out: Record<string, unknown> = { ...o };
    for (const [k, v] of Object.entries(base)) out[k] = over(v, o[k]);
    return out;
  }
  return own;
}
const dictionaries: Record<string, Dictionary & { glossary?: GlossaryText }> = {
  en,
  ...Object.fromEntries(Object.entries(translated).map(([code, d]) => [code, over(en, d) as Dictionary & { glossary?: GlossaryText }])),
};

export type Lang = string;
export const languages = Object.keys(dictionaries);
export const defaultLang: Lang = "en";

/** Each language's own name for itself, in the order shown in the language menu. */
export const languageNames: Record<string, string> = {
  en: "English", hi: "हिन्दी", bn: "বাংলা", mr: "मराठी", te: "తెలుగు", ta: "தமிழ்", gu: "ગુજરાતી", kn: "ಕನ್ನಡ", od: "ଓଡ଼ିଆ", ml: "മലയാളം", pa: "ਪੰਜਾਬੀ", as: "অসমীয়া",
};

export function getDictionary(lang: string): Dictionary {
  return dictionaries[lang] ?? dictionaries[defaultLang];
}

/** Translated glossary wording for a language, or undefined for English. */
export function getGlossaryText(lang: string): GlossaryText | undefined {
  return dictionaries[lang]?.glossary;
}

export function formatDate(iso: string | null, locale: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat(locale, { day: "numeric", month: "short", year: "numeric", timeZone: "Asia/Kolkata" }).format(d);
}
