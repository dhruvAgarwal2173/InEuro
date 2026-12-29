// Reads a short spoken answer to one of OUR OWN questions out of a transcript, in code (docs/FLOW.md 2.11),
// so a follow-up costs a transcription and no model call. Pure: no React, no network, no storage.
// It never guesses: no clear answer gives null, and the page then shows the choices to tap.
//
// The transcript comes from POST /v1/intake/voice (saaras:v4, mode "codemix"): the speaker's own
// language in its own script, with English words left in Latin letters. It is NOT an English
// translation. So a state can arrive as "Tamil Nadu", "तमिलनाडु" or "தமிழ்நாடு".
//
// How it copes with eleven scripts without eleven tables: Unicode lays the nine Indian scripts we
// publish in (Devanagari, Bengali, Gurmukhi, Gujarati, Odia, Tamil, Telugu, Kannada, Malayalam) on
// the same grid, so ONE 128-slot table turns any of them into rough Latin letters. Names are then
// compared on a loose key that ignores what romanised spellings disagree about (long vowels,
// the unwritten "a", k/g, t/d, p/b, s/sh/ch/j).

export const STATE_CODES = ["AN","AP","AR","AS","BR","CH","CG","DH","DL","GA","GJ","HR","HP","JK","JH","KA","KL","LA","LD","MP","MH","MN","ML","MZ","NL","OD","PY","PB","RJ","SK","TN","TS","TR","UP","UK","WB"] as const;

// ---- 1. any Indian script -> rough Latin ---------------------------------------------------------

const GRID: Record<number, string> = {
  0x02: "n", // anusvara
  0x05: "a", 0x06: "a", 0x07: "i", 0x08: "i", 0x09: "u", 0x0a: "u", 0x0b: "ri", 0x0d: "e", 0x0e: "e", 0x0f: "e", 0x10: "ai", 0x11: "o", 0x12: "o", 0x13: "o", 0x14: "au",
  0x15: "k", 0x16: "kh", 0x17: "g", 0x18: "gh", 0x19: "n", 0x1a: "ch", 0x1b: "chh", 0x1c: "j", 0x1d: "jh", 0x1e: "n",
  0x1f: "t", 0x20: "th", 0x21: "d", 0x22: "dh", 0x23: "n", 0x24: "t", 0x25: "th", 0x26: "d", 0x27: "dh", 0x28: "n", 0x29: "n",
  0x2a: "p", 0x2b: "ph", 0x2c: "b", 0x2d: "bh", 0x2e: "m", 0x2f: "y", 0x30: "r", 0x31: "r", 0x32: "l", 0x33: "l", 0x34: "l", 0x35: "v", 0x36: "sh", 0x37: "sh", 0x38: "s", 0x39: "h",
  0x3e: "a", 0x3f: "i", 0x40: "i", 0x41: "u", 0x42: "u", 0x43: "ri", 0x45: "e", 0x46: "e", 0x47: "e", 0x48: "ai", 0x49: "o", 0x4a: "o", 0x4b: "o", 0x4c: "au",
  0x58: "k", 0x59: "kh", 0x5a: "g", 0x5b: "j", 0x5c: "r", 0x5d: "r", 0x5e: "ph", 0x5f: "y", // 5c, 5d: the flapped d of "Chandigarh"
};
const VIRAMA = 0x4d;
const NUKTA = 0x3c;
// letters that sit off the common grid
const OWN: Record<number, string> = {
  0x09ce: "t", 0x09f0: "r", 0x09f1: "v", // Bengali khanda ta; Assamese ra and wa
  0x0a70: "n", 0x0a71: "", // Gurmukhi tippi (nasal) and addak (doubles the next letter)
  0x0b71: "v", // Odia wa
  0x0d7a: "n", 0x0d7b: "n", 0x0d7c: "r", 0x0d7d: "l", 0x0d7e: "l", 0x0d7f: "k", // Malayalam letters with no vowel
};
const isIndic = (c: number) => c >= 0x0900 && c <= 0x0d7f;
const SILENT_END = [0x0900, 0x0980, 0x0a00, 0x0a80]; // Devanagari, Bengali, Gurmukhi, Gujarati
const hasIndic = (s: string) => /[\u0900-\u0d7f]/.test(s);
const inTamil = (s: string) => /[\u0b80-\u0bff]/.test(s);
const isConsonant = (off: number) => (off >= 0x15 && off <= 0x39) || (off >= 0x58 && off <= 0x5f);

/**
 * One word in any of the nine scripts, as rough Latin letters. Latin letters pass through in lower case.
 * `silentEnd`: Hindi, Marathi, Bengali, Punjabi and Gujarati do not say the unwritten "a" after the last letter
 * of a word. Place names are compared that way, so "अगर" (if) is "agar" and never "आगरा" (Agra).
 */
export function roman(word: string, silentEnd = false): string {
  let out = "";
  const cs = [...word.normalize("NFC")].map((ch) => ch.codePointAt(0)!);
  for (let i = 0; i < cs.length; i++) {
    const c = cs[i];
    if (!isIndic(c)) {
      const ch = String.fromCodePoint(c).toLowerCase();
      if (/[a-z]/.test(ch)) out += ch;
      continue;
    }
    if (c in OWN) {
      out += OWN[c];
      continue;
    }
    if ((c === 0x0d02 || c === 0x0c02 || c === 0x0c82) && i === cs.length - 1) {
      out += "m"; // the Malayalam, Telugu and Kannada nasal dot is "m" at the end of a word: കേരളം is "keralam", అస్సాం is "assam"
      continue;
    }
    const off = c & 0x7f;
    if (off === NUKTA || off === VIRAMA) continue;
    const dotted = cs[i + 1] !== undefined && isIndic(cs[i + 1]) && (cs[i + 1] & 0x7f) === NUKTA;
    const letters = dotted && (off === 0x21 || off === 0x22) ? "r" : GRID[off]; // d with a dot below is the flapped "r" of "Chandigarh" and "Odisha"
    if (letters === undefined) continue; // signs we do not need: candrabindu, visarga, digits
    out += letters;
    if (!isConsonant(off)) continue;
    // a consonant carries an unwritten "a" unless a vowel sign or the virama follows
    let next = cs[i + 1];
    if (next !== undefined && isIndic(next) && (next & 0x7f) === NUKTA) next = cs[i + 2];
    const nextOff = next !== undefined && isIndic(next) && !(next in OWN) ? next & 0x7f : -1;
    if (silentEnd && next === undefined && SILENT_END.includes(c & ~0x7f)) continue;
    if (!((nextOff >= 0x3e && nextOff <= 0x4c) || nextOff === VIRAMA)) out += "a";
  }
  return out;
}

/** Vowels kept, lengths ignored: for yes and no words. "haan", "हां" -> "han"; "नहीं" -> "nahin". */
export function plain(word: string, silentEnd = false): string {
  return roman(word, silentEnd).replace(/aa+/g, "a").replace(/ee+|ii+/g, "i").replace(/oo+|uu+/g, "u");
}

/**
 * The firm key for names: the unwritten "a" and vowel lengths are ignored, e/i and o/u are not told apart,
 * and an "h" after a consonant is dropped. "Bihar", "बिहार" -> "bihr"; "bahar" (outside) -> "bhr".
 */
export function firm(words: string): string {
  let s = words.split(/\s+/).map((x) => roman(x)).join("");
  s = s.replace(/c(?=[eiy])/g, "s").replace(/chh|ch|sh/g, "s").replace(/jh/g, "j").replace(/kh|ck|q/g, "k").replace(/gh/g, "g").replace(/th/g, "t").replace(/dh/g, "d").replace(/ph|f/g, "p").replace(/bh/g, "b").replace(/zh/g, "l").replace(/rh/g, "r");
  s = s.replace(/c/g, "k").replace(/x/g, "ks").replace(/z/g, "j").replace(/w/g, "v");
  s = s.replace(/a/g, "").replace(/[ey]/g, "i").replace(/o/g, "u").replace(/m(?=[pb])/g, "n"); // the nasal dot is written n; before p and b it is said m
  return s.replace(/(.)\1+/g, "$1");
}

/**
 * The loose key: the firm key with k/g, t/d, p/b and s/j no longer told apart, because Tamil writes each pair
 * with one letter and romanised spellings swap them. "Tamil Nadu", "तमिलनाडु", "தமிழ்நாடு" -> "tmilntu".
 * Only trusted for names whose key has five letters or more.
 */
export function loose(words: string): string {
  return firm(words).replace(/g/g, "k").replace(/d/g, "t").replace(/b/g, "p").replace(/j/g, "s").replace(/(.)\1+/g, "$1");
}

// ---- 2. states ---------------------------------------------------------------------------------------

// State names in Latin spellings: today's name, old names, common romanised local names, and the parts people
// say alone. A name in another script is listed only where its letters do not come out as one of the Latin
// spellings (the test checks every script form we know against this table).
const NAMES: Record<string, string[]> = {
  AN: ["andaman and nicobar islands", "andaman and nicobar", "andaman nicobar", "andaman", "nicobar", "andaman aur nicobar", "andaman o nicobar"],
  AP: ["andhra pradesh", "andhra", "andhra pradeshamu", "आंध्र", "आन्ध्र", "ఆంధ్ర", "ఆంధ్రా", "ஆந்திரா", "ஆந்திரப் பிரதேசம்", "ஆந்திர பிரதேசம்"],
  AR: ["arunachal pradesh", "arunachal"],
  AS: ["assam", "asom", "axom", "asam", "असम", "आसाम", "অসম", "আসাম", "அசாம்", "అస్సాం", "ఆసాం", "ಅಸ್ಸಾಂ", "അസം", "આસામ", "ਅਸਾਮ", "ଆସାମ"],
  BR: ["bihar", "பீகார்", "பீஹார்"],
  CH: ["chandigarh", "chandigad"],
  CG: ["chhattisgarh", "chattisgarh", "chhattisgad", "chattisgad"],
  DH: ["dadra and nagar haveli and daman and diu", "dadra and nagar haveli", "dadra nagar haveli", "dadra", "nagar haveli", "daman and diu", "daman diu", "daman", "daman aur diu", "diu", "दमन", "दादरा", "दीव", "દમણ", "દીવ"],
  DL: ["delhi", "new delhi", "dilli", "dehali", "dalhi", "dehli", "டெல்லி", "தில்லி", "nai dilli", "navi dilli", "nayi dilli", "delhi ncr"],
  GA: ["goa", "gova", "gomantak", "गोवा", "गोआ", "গোয়া", "গোৱা", "ગોવા", "ਗੋਆ", "ଗୋଆ", "கோவா", "గోవా", "ಗೋವಾ", "ಗೋವ", "ഗോവ"],
  GJ: ["gujarat", "gujrat"],
  HR: ["haryana", "hariyana"],
  HP: ["himachal pradesh", "himachal"],
  JK: ["जम्मू", "ਜੰਮੂ", "jammu and kashmir", "jammu kashmir", "jammu aur kashmir", "jammu o kashmir", "jammu", "kashmir", "j and k"],
  JH: ["jharkhand", "jhadkhand"],
  KA: ["karnataka", "karnatak"],
  KL: ["kerala", "keralam", "keral"],
  LA: ["ladakh", "ladak", "लद्दाख"],
  LD: ["lakshadweep", "lakshadvip"],
  MP: ["madhya pradesh", "madhyapradesh", "மத்தியப் பிரதேசம்", "மத்திய பிரதேசம்"],
  MH: ["maharashtra", "மகாராஷ்டிரா", "மகாராஷ்டிரம்"],
  MN: ["manipur"],
  ML: ["meghalaya"],
  MZ: ["mizoram"],
  NL: ["nagaland", "nagalaind"],
  OD: ["odisha", "orissa", "odisa", "orisha", "orisa", "udisa", "ஒடிசா", "ஒரிசா"],
  PY: ["puducherry", "pondicherry", "puduchery", "pondy", "pandicheri", "puthucheri"],
  PB: ["punjab", "panjab", "பஞ்சாப்"],
  RJ: ["rajasthan"],
  SK: ["sikkim"],
  TN: ["tamil nadu", "tamilnad", "tamilunadu", "tamilnaru", "tamilnat", "tamizh nadu", "tamilagam"],
  TS: ["telangana", "telengana"],
  TR: ["tripura"],
  UP: ["uttar pradesh", "uttarpradesh", "உத்தரப் பிரதேசம்", "உத்தர பிரதேசம்"],
  UK: ["uttarakhand", "uttaranchal"],
  WB: ["west bengal", "bengal", "bangal", "পশ্চিম বাংলা", "pachhami bangal", "paschim bengal", "paschim bangal", "paschim banga", "paschimbanga", "paschim bangla", "pashchim bang", "merku vangalam"],
};

// Towns that lie in one state only. A town is weaker evidence than a state's own name, and a short town name
// read loosely collides with ordinary words ("phone" has the sounds of Pune, "khushi" of Kochi, "chini" of
// Chennai). So a town counts loosely only when its key has six letters or more (Hyderabad, Bengaluru,
// Coimbatore). A shorter one must match letter for letter, and its common spellings in other scripts are listed.
const TOWNS: Record<string, string[]> = {
  AN: ["port blair"],
  AP: ["visakhapatnam", "vizag", "vijayawada", "guntur", "tirupati"],
  AR: ["itanagar"],
  AS: ["guwahati", "gauhati"],
  BR: ["patna", "पटना"],
  CG: ["raipur", "रायपुर"],
  DH: ["silvassa"],
  GA: ["panaji", "panjim", "margao", "पणजी"],
  GJ: ["ahmedabad", "amdavad", "surat", "rajkot", "vadodara", "baroda", "morbi", "सूरत", "અમદાવાદ", "સુરત", "રાજકોટ", "વડોદરા", "अहमदाबाद", "राजकोट", "वडोदरा", "बड़ौदा"],
  HR: ["gurgaon", "gurugram", "faridabad", "panipat", "गुड़गांव", "गुरुग्राम", "पानीपत"],
  HP: ["shimla", "शिमला"],
  JK: ["srinagar"],
  JH: ["ranchi", "jamshedpur", "रांची", "राँची"],
  KA: ["bengaluru", "bangalore", "banglore", "mysuru", "mysore", "mangaluru", "mangalore", "hubli", "hubballi", "बैंगलोर", "बेंगलोर", "बंगलौर", "बंगलोर", "બેંગ્લોર", "બેંગલોર"],
  KL: ["kochi", "cochin", "thiruvananthapuram", "trivandrum", "kozhikode", "calicut", "kollam", "कोच्चि", "कोची", "കൊച്ചി"],
  LA: ["leh", "लेह"],
  LD: ["kavaratti"],
  MP: ["indore", "bhopal", "jabalpur", "भोपाल", "इंदौर", "इन्दौर"],
  MH: ["mumbai", "bombay", "pune", "poona", "nagpur", "nashik", "nasik", "thane", "मुंबई", "मुम्बई", "बंबई", "पुणे", "पूना", "नागपुर", "नाशिक", "नासिक", "ठाणे"],
  MN: ["imphal"],
  ML: ["shillong"],
  MZ: ["aizawl"],
  NL: ["kohima", "dimapur"],
  OD: ["bhubaneswar", "bhubaneshwar", "cuttack", "कटक"],
  PY: ["karaikal", "yanam"],
  PB: ["ludhiana", "amritsar", "jalandhar", "लुधियाना", "जालंधर"],
  RJ: ["jaipur", "jodhpur", "bhilwara", "जयपुर", "जोधपुर"],
  SK: ["gangtok"],
  TN: ["chennai", "madras", "coimbatore", "kovai", "tiruppur", "tirupur", "madurai", "karur", "erode", "चेन्नई", "चेन्नै", "மதுரை", "ஈரோடு"],
  TS: ["hyderabad", "haidarabad", "secunderabad", "warangal"],
  TR: ["agartala", "अगरतला"],
  UP: ["kanpur", "lucknow", "lakhnau", "noida", "agra", "varanasi", "banaras", "benares", "moradabad", "meerut", "ghaziabad", "bhadohi", "firozabad", "saharanpur", "aligarh", "aligad", "आगरा", "कानपुर", "लखनऊ", "नोएडा", "वाराणसी", "बनारस", "मेरठ", "अलीगढ़"],
  UK: ["dehradun", "haridwar"],
  WB: ["kolkata", "calcutta", "howrah", "siliguri", "कोलकाता", "कलकत्ता", "কলকাতা"],
};

// Two-letter short forms, said as letters. "up" and "ap" are also ordinary words ("speak up", "aap"), so a
// short form counts only in an answer of at most four words, compared as it is written (never by its sounds),
// and then only when it is the whole answer or is written in capitals. "UK" is left out on purpose: it is also a country.
const LETTERS: Record<string, string[]> = {
  UP: ["up", "u p", "यूपी", "यू पी"],
  MP: ["mp", "m p", "एमपी", "एम पी"],
  AP: ["ap", "a p", "एपी", "ए पी"],
  HP: ["hp", "h p", "एचपी", "एच पी"],
  TN: ["tn", "t n", "टीएन", "टी एन"],
  JK: ["jk", "j k", "j and k", "जेके", "जे के", "जे एंड के"],
  WB: ["wb", "w b"],
};

// Three ways to hold a state's name, by how much of it there is to go on:
//   loose key of 5 letters or more -> byLoose   (most states)
//   else firm key of 4 or more      -> byFirm    (Bihar, Kerala, Odisha: "bahar", "karela" and "desh" must not match)
//   else                            -> byPlain   (Goa, Assam, Diu: letter for letter, and one word only)
// A town: loose key of 6 letters or more -> byLoose, else byPlain.
const byLoose = new Map<string, string>();
const byFirm = new Map<string, string>();
const byPlain = new Map<string, string>();
const byLetters = new Map<string, string>();
export const TABLE_PROBLEMS: string[] = []; // filled at load; the test expects it to be empty
// Tamil writes k/g, t/d and p/b with one letter each, so a Tamil spelling's key is rougher than any other
// ("பீகார்", Bihar, has the key of the Hindi word for worry). A key that only a Tamil spelling gives is
// used for Tamil words only.
const tamilOnly = new Map<Map<string, string>, Set<string>>([[byLoose, new Set()], [byFirm, new Set()], [byPlain, new Set()]]);
const put = (map: Map<string, string>, key: string, code: string, from: string) => {
  const had = map.get(key);
  if (had && had !== code) TABLE_PROBLEMS.push(`"${from}" (${code}) has the key of ${had}: ${key}`);
  if (inTamil(from) && !had) tamilOnly.get(map)?.add(key);
  else if (!inTamil(from)) tamilOnly.get(map)?.delete(key);
  map.set(key, code);
};
/** The code a key stands for, when the words it was made from may use that key. */
const held = (map: Map<string, string>, key: string, said: string) => (tamilOnly.get(map)!.has(key) && !inTamil(said) ? undefined : map.get(key));
// A short everyday name whose rough key is an ordinary word elsewhere: "pondy" has the key of Telugu "పొందిన" (received).
const LETTER_FOR_LETTER = ["pondy"];
const plainKey = (words: string) => words.split(/\s+/).map((w) => plain(w, true)).join(""); // for places
const saidKey = (words: string) => words.split(/\s+/).map((w) => plain(w)).join(""); // for yes and no words
const asWritten = (words: string) => words.normalize("NFC").toLowerCase().replace(/\s+/g, "");
const inCapitals = (words: string) => !/[a-z]/.test(words.replace(/\band\b/g, ""));
const listedAs = new Set<string>(); // the names of several words, as written
for (const n of [...Object.values(NAMES), ...Object.values(TOWNS)].flat()) if (/\s/.test(n)) listedAs.add(n);
for (const [code, names] of Object.entries(NAMES))
  for (const n of names) {
    if (LETTER_FOR_LETTER.includes(n)) put(byPlain, plainKey(n), code, n);
    else if (loose(n).length >= 5) put(byLoose, loose(n), code, n);
    else if (firm(n).length >= 4) put(byFirm, firm(n), code, n);
    else put(byPlain, plainKey(n), code, n);
  }
for (const [code, names] of Object.entries(TOWNS))
  for (const n of names) {
    if (loose(n).length >= 6) put(byLoose, loose(n), code, n);
    else put(byPlain, plainKey(n), code, n);
  }
for (const [code, names] of Object.entries(LETTERS)) for (const n of names) put(byLetters, asWritten(n), code, n);

// The joiners some scripts put inside a word (U+200C, U+200D) are dropped first: they must not cut it in two.
const words = (text: string) => text.normalize("NFC").replace(/[\u200c\u200d]/g, "").split(/[^\p{L}\p{M}]+/u).filter(Boolean);
const MAX_WORDS = 40; // a follow-up answer is short; anything longer is not read

// A rough key throws most of a word away, so ordinary words land on place names: "daily" and "delay" have
// the key of Dilli, "measure" of Mysore, Bengali "দিলে" (gave) of Delhi. So two kinds of match must also be
// SPELT nearly as one of the spellings listed for that place, vowels and all: any word in Latin letters, and
// any match on a short name's firm key. One letter out in a short name, two or three in a long one
// ("Maharastra", "Uttrakhand", "Banglore", "हरयाणा" still pass).
const spelt = plainKey; // letters and vowels kept; only the length of a vowel is ignored
const SPELLINGS: Record<string, string[]> = {};
for (const table of [NAMES, TOWNS]) for (const [code, names] of Object.entries(table)) for (const n of names) (SPELLINGS[code] ??= []).push(spelt(n));
function lettersOut(a: string, b: string, most: number): number {
  if (Math.abs(a.length - b.length) > most) return most + 1;
  let row = Array.from({ length: b.length + 1 }, (_, j) => j);
  for (let i = 1; i <= a.length; i++) {
    const next = [i];
    for (let j = 1; j <= b.length; j++) next[j] = Math.min(row[j] + 1, next[j - 1] + 1, row[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1));
    row = next;
  }
  return row[b.length];
}
const speltLike = (span: string, code: string) => {
  const s = spelt(span);
  return (SPELLINGS[code] ?? []).some((n) => {
    const most = n.length <= 7 ? 1 : n.length <= 11 ? 2 : 3;
    return lettersOut(s, n, most) <= most;
  });
};

// Hindi words that have a place's sounds in a different order of vowels, which no key here can tell apart:
// "गुजरता" (passes) from गुजरात, "दिलाया" (got it for someone) from दिल्ली. Compared as written. Never a place.
const ORDINARY = new Set(["गुजरता", "गुजरते", "गुजरती", "गुजारता", "गुजारते", "गुजारती", "दिलाया", "दिलाई", "दिलाए", "दिलाये", "दिली", "ढीली", "डेली"]);
const ordinary = (word: string) => ORDINARY.has(word.normalize("NFC").replace(/\u093c/g, ""));

// What a language joins to the end of a place's name, as the rough key shows it: Kannada -ದಿಂದ -ದಲ್ಲಿ -ದ -ನಲ್ಲಿ,
// Gujarati -માં -થી -ના -ની -નો -નું, Marathi -त -तून -मध्ये -चा -तील, Tamil and Malayalam -இல் -வில் -ത്തിൽ,
// Telugu -లో -లోని -నుండి -నుంచి, Bengali -ে -ের -তে, Odia -ରେ -ରୁ, Assamese -ত.
const ENDINGS = new Set(["t", "tint", "tli", "i", "nli", "inli", "mn", "ti", "n", "ni", "nu", "nun", "mnti", "tun", "mti", "mtun", "s", "il", "til", "vil", "it", "lu", "luni", "nunti", "nunsi", "unsi", "r", "ir", "ri", "ru"]);

/** Every state named in the transcript. Longest names first, and a word is used once. */
export function statesIn(text: string): string[] {
  const w = words(text).slice(0, MAX_WORDS);
  const used = new Array<boolean>(w.length).fill(false);
  const found = new Set<string>();
  for (let n = Math.min(7, w.length); n >= 1; n--)
    for (let i = 0; i + n <= w.length; i++) {
      if (used.slice(i, i + n).some(Boolean)) continue;
      const span = w.slice(i, i + n).join(" ");
      if (n === 1 && ordinary(span)) continue;
      // letter for letter means the words as said: "go a" is not Goa, though a town of two words ("port blair") is listed as two
      const exact = held(byPlain, plainKey(span), span);
      const long = loose(span).length >= 5 ? held(byLoose, loose(span), span) : undefined;
      const short = long ? undefined : held(byFirm, firm(span), span);
      const bySound = long ?? short ?? (exact && (n === 1 || listedAs.has(span.toLowerCase())) ? exact : undefined);
      const code =
        (bySound && ((hasIndic(span) && !short) || speltLike(span, bySound)) ? bySound : undefined) ??
        (w.length <= 4 && (n === w.length || inCapitals(span)) ? byLetters.get(asWritten(span)) : undefined);
      if (!code) continue;
      found.add(code);
      for (let k = i; k < i + n; k++) used[k] = true;
    }
  // Several languages join an ending to the name ("ಕರ್ನಾಟಕದಿಂದ" from Karnataka, "ગુજરાતમાં" in Gujarat, "महाराष्ट्रात").
  // A single word in one of those scripts that begins with a long name and ends in one of the endings listed is that
  // name. English joins nothing: "foundation" is not Pondy and "temporary" is not Dimapur.
  for (let i = 0; i < w.length; i++) {
    if (used[i] || !hasIndic(w[i]) || ordinary(w[i])) continue;
    const key = loose(w[i]);
    if (key.length < 6) continue;
    const starts = new Set<string>();
    // "Gujarati", "Punjabi", "Bengali" name a language or a people, not the place someone works from
    const people = /(i|ee|y)$/.test(roman(w[i]));
    for (const [name, code] of byLoose)
      if (key.startsWith(name) && ENDINGS.has(key.slice(name.length)) && !(people && key.length - name.length === 1) && held(byLoose, name, w[i])) starts.add(code);
    if (starts.size === 1) found.add([...starts][0]);
  }
  return [...found];
}

/**
 * The one state the answer names, or null when it names none or more than one.
 * An answer with a "no" in it ("Goa nahi", "not Delhi") is not read at all: it may be naming the place they are not in.
 */
export function hearState(text: string, spokenIn = ""): string | null {
  const all = statesIn(text);
  if (all.length !== 1) return null;
  return says(text, spokenIn)?.no ? null : all[0];
}

// ---- 3. yes and no -----------------------------------------------------------------------------------

type Word = string | [word: string, ...langs: string[]]; // with languages: counted only when that language was heard
const YES: Word[] = [
  "yes", "yeah", "yep", "yup", ["ya", "en"], ["yah", "en"], "already", "haan", "han", "ha", "haanji", "hanji", "bilkul", // "ya" only in English: in Hindi "या" is "or", in Bengali "যা" is "go"
  "हाँ", "हां", "हा", "बिलकुल", "बिल्कुल", // Hindi; Marathi and Gujarati "ha" too
  ["हो", "mr"], ["होय", "mr"], ["ho", "mr"], ["hoy", "mr", "as"],
  "হ্যাঁ", "হ্যা", "হাঁ", "hyan", "hya", ["হয়", "as"], ["হয়", "as"],
  ["ஆம்", "ta"], ["ஆமா", "ta"], ["ஆமாம்", "ta"], ["aam", "ta"], ["aama", "ta"], ["amam", "ta"],
  "అవును", "avunu", "ಹೌದು", "haudu", "houdu", ["അതെ", "ml"], ["അതേ", "ml"], ["athe", "ml"], // Malayalam only: its sounds are Hindi "आते" (they come) and English "ate"
  "હા", "ਹਾਂ", "ਹਾਂਜੀ", "ହଁ",
];
// polite words that mean yes only when nothing says no ("ji" against "ji nahi").
// "ok" is not here: said alone it only shows the person heard the question.
const SOFT: Word[] = ["ji", "जी", "ਜੀ", "જી"];
// Words of someone who is not sure. With one of these the answer is not read at all: "not sure", "pata nahi"
// and "I do not know" all carry a "no" word, and none of them means "we do not export".
const UNSURE: Word[] = ["sure", "know", "idea", "maybe", "perhaps", "pata", "maloom", "malum", "shayad", "पता", "मालूम", "शायद"];
const NO: Word[] = [
  "no", "nope", "not", "never", "nahi", "nahin", "nahee", "nhi", "nai hai",
  "नहीं", "नही", "नहि", "नाही", ["नको", "mr"],
  ["নাই", "bn", "as"], "নেই", ["নহয়", "as"], ["নহয়", "as"],
  "இல்லை", "இல்ல", "illai", "illa", "లేదు", "ledu", "కాదు", "ಇಲ್ಲ", "ഇല്ല",
  ["નથી", "gu"], ["nathi", "gu"], "ਨਹੀਂ", "ନାହିଁ", "ନାହିଁ", // Gujarati only: in Bengali "নথি" is a document
];
// "na" is "no" in Bengali, Gujarati, Punjabi, Odia and Assamese, but in Hindi it is also the tag at the end of
// "we do, na?". So outside those languages it counts only as the first word.
const NA: Word[] = ["na", "naa", "ना", "না", "ના", "ਨਾ", "ନା"];
const NA_ANYWHERE = ["bn", "gu", "pa", "od", "or", "as"];

const keysOf = (list: Word[], lang: string) => {
  const out = new Set<string>();
  for (const w of list) {
    const [word, ...langs] = typeof w === "string" ? [w] : w;
    if (langs.length && !langs.includes(lang)) continue;
    out.add(saidKey(word));
  }
  return out;
};

/** What the words of an answer say: a yes word, a no word, a word of someone who is not sure. */
function says(text: string, spokenIn: string): { yes: boolean; no: boolean; unsure: boolean } | null {
  const lang = spokenIn.toLowerCase().split("-")[0];
  const w = words(text).slice(0, MAX_WORDS).map((x) => plain(x)).filter(Boolean);
  if (!w.length) return null;
  const yes = keysOf(YES, lang), soft = keysOf(SOFT, lang), no = keysOf(NO, lang), na = keysOf(NA, lang), unsure = keysOf(UNSURE, lang);
  const pairs = w.slice(0, -1).map((x, i) => x + w[i + 1]); // "nai hai" is listed as two words
  const saysNo = w.some((x) => no.has(x)) || pairs.some((x) => no.has(x)) || (NA_ANYWHERE.includes(lang) ? w.some((x) => na.has(x)) : na.has(w[0]));
  return { yes: w.some((x) => yes.has(x)) || (!saysNo && w.some((x) => soft.has(x))), no: saysNo, unsure: w.some((x) => unsure.has(x)) };
}

/** true for a yes, false for a no, null when the answer is not clearly one of them. `spokenIn` is the language heard, e.g. "hi-IN". */
export function hearYesNo(text: string, spokenIn = ""): boolean | null {
  // A question is not an answer. The page's own question holds the word "already", so someone who says it
  // back ("Do you already sell… what is that?") must not be taken to have said yes.
  if (/[?？]/.test(text)) return null;
  const s = says(text, spokenIn);
  if (!s || s.unsure) return null; // not sure is not an answer: the choices are shown instead
  if (s.yes && s.no) return null; // "haan… nahi": do not guess
  if (s.no) return false;
  return s.yes ? true : null;
}

// ---- 4. the state box (typing) ------------------------------------------------------------------------

/** Codes whose name or other spellings contain what was typed. Generous on purpose: the person picks from what is shown. */
export function filterStates(typed: string, label: (code: string) => string): string[] {
  const q = firm(typed);
  const raw = typed.trim().toLowerCase();
  if (!raw) return [];
  const letters = raw.replace(/[^a-z]/g, ""); // "j&k" and "u.p." are typed with marks between the letters
  const score = (code: string): number => {
    const name = label(code);
    if (letters.length <= 3 && raw.length <= 5 && (code.toLowerCase() === letters || [...(LETTERS[code] ?? [])].includes(letters))) return 0; // "up", "tn", "mp", "j&k", "u.p."
    if (name.toLowerCase().startsWith(raw)) return 1;
    if (name.toLowerCase().split(/\s+/).some((p) => p.startsWith(raw))) return 2;
    if (q.length >= 2 && firm(name).startsWith(q)) return 3;
    if (q.length >= 3 && [...(NAMES[code] ?? []), ...(TOWNS[code] ?? [])].some((n) => firm(n).startsWith(q))) return 4; // old names and towns: "orissa", "pondy", "surat"
    if (q.length >= 3 && firm(name).includes(q)) return 5;
    return -1;
  };
  return STATE_CODES.map((code) => ({ code, s: score(code), name: label(code) }))
    .filter((x) => x.s >= 0)
    .sort((a, b) => a.s - b.s || a.name.localeCompare(b.name))
    .map((x) => x.code);
}
