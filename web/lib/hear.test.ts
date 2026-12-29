import { describe, expect, test } from "bun:test";
import { STATE_CODES, TABLE_PROBLEMS, filterStates, firm, hearState, hearYesNo, loose, plain, roman, statesIn } from "./hear";

const EN: Record<string, string> = { AN: "Andaman and Nicobar Islands", AP: "Andhra Pradesh", AR: "Arunachal Pradesh", AS: "Assam", BR: "Bihar", CH: "Chandigarh", CG: "Chhattisgarh", DH: "Dadra and Nagar Haveli and Daman and Diu", DL: "Delhi", GA: "Goa", GJ: "Gujarat", HR: "Haryana", HP: "Himachal Pradesh", JK: "Jammu and Kashmir", JH: "Jharkhand", KA: "Karnataka", KL: "Kerala", LA: "Ladakh", LD: "Lakshadweep", MP: "Madhya Pradesh", MH: "Maharashtra", MN: "Manipur", ML: "Meghalaya", MZ: "Mizoram", NL: "Nagaland", OD: "Odisha", PY: "Puducherry", PB: "Punjab", RJ: "Rajasthan", SK: "Sikkim", TN: "Tamil Nadu", TS: "Telangana", TR: "Tripura", UP: "Uttar Pradesh", UK: "Uttarakhand", WB: "West Bengal" };

// Hindi (Devanagari) for all 36, as a Hindi or Marathi transcript would write them.
const HI: Record<string, string[]> = {
  AN: ["अंडमान और निकोबार द्वीप समूह", "अंडमान निकोबार", "अंडमान"], AP: ["आंध्र प्रदेश", "आंध्रप्रदेश", "आन्ध्र प्रदेश"], AR: ["अरुणाचल प्रदेश"], AS: ["असम", "आसाम"], BR: ["बिहार"],
  CH: ["चंडीगढ़", "चंडीगढ", "चण्डीगढ़"], CG: ["छत्तीसगढ़", "छत्तीसगढ"], DH: ["दादरा और नगर हवेली और दमन और दीव", "दमन और दीव", "दमन", "दादरा नगर हवेली", "दीव"], DL: ["दिल्ली", "नई दिल्ली", "देल्ही"],
  GA: ["गोवा", "गोआ"], GJ: ["गुजरात"], HR: ["हरियाणा", "हरयाणा"], HP: ["हिमाचल प्रदेश", "हिमाचल"], JK: ["जम्मू और कश्मीर", "जम्मू कश्मीर", "जम्मू-कश्मीर", "कश्मीर"], JH: ["झारखंड", "झारखण्ड"],
  KA: ["कर्नाटक"], KL: ["केरल", "केरळ"], LA: ["लद्दाख"], LD: ["लक्षद्वीप"], MP: ["मध्य प्रदेश", "मध्यप्रदेश"], MH: ["महाराष्ट्र"], MN: ["मणिपुर"], ML: ["मेघालय"], MZ: ["मिज़ोरम", "मिजोरम"],
  NL: ["नागालैंड", "नागालैण्ड"], OD: ["ओडिशा", "उड़ीसा", "ओड़िशा"], PY: ["पुदुच्चेरी", "पुडुचेरी", "पांडिचेरी"], PB: ["पंजाब"], RJ: ["राजस्थान"], SK: ["सिक्किम"],
  TN: ["तमिलनाडु", "तमिल नाडु", "तामिळनाडू"], TS: ["तेलंगाना", "तेलंगाणा"], TR: ["त्रिपुरा"], UP: ["उत्तर प्रदेश", "उत्तरप्रदेश"], UK: ["उत्तराखंड", "उत्तराखण्ड", "उत्तरांचल"], WB: ["पश्चिम बंगाल", "बंगाल"],
};
// Each state in the script of its own main language, plus the big states as other languages write them.
const OTHER: [string, string][] = [
  ["TN", "தமிழ்நாடு"], ["TN", "தமிழ் நாடு"], ["TN", "తమిళనాడు"], ["TN", "ತಮಿಳುನಾಡು"], ["TN", "തമിഴ്നാട്"], ["TN", "তামিলনাড়ু"], ["TN", "તમિલનાડુ"], ["TN", "ਤਮਿਲਨਾਡੂ"], ["TN", "ତାମିଲନାଡୁ"],
  ["KL", "കേരളം"], ["KL", "കേരള"], ["KL", "கேரளா"], ["KL", "కేరళ"], ["KL", "ಕೇರಳ"], ["KL", "কেরল"], ["KL", "કેરળ"],
  ["KA", "ಕರ್ನಾಟಕ"], ["KA", "కర్ణాటక"], ["KA", "கர்நாடகா"], ["KA", "കർണാടക"], ["KA", "কর্ণাটক"], ["KA", "કર્ણાટક"],
  ["AP", "ఆంధ్ర ప్రదేశ్"], ["AP", "ఆంధ్రప్రదేశ్"], ["AP", "ஆந்திரப் பிரதேசம்"], ["AP", "ಆಂಧ್ರ ಪ್ರದೇಶ"], ["AP", "অন্ধ্র প্রদেশ"],
  ["TS", "తెలంగాణ"], ["TS", "தெலங்கானா"], ["TS", "ತೆಲಂಗಾಣ"], ["TS", "তেলেঙ্গানা"], ["TS", "તેલંગાણા"],
  ["MH", "महाराष्ट्र"], ["MH", "মহারাষ্ট্র"], ["MH", "મહારાષ્ટ્ર"], ["MH", "மகாராஷ்டிரா"], ["MH", "మహారాష్ట్ర"], ["MH", "ಮಹಾರಾಷ್ಟ್ರ"], ["MH", "ਮਹਾਰਾਸ਼ਟਰ"],
  ["GJ", "ગુજરાત"], ["GJ", "গুজরাট"], ["GJ", "குஜராத்"], ["GJ", "గుజరాత్"], ["GJ", "ಗುಜರಾತ್"], ["GJ", "ਗੁਜਰਾਤ"], ["GJ", "ଗୁଜରାଟ"],
  ["PB", "ਪੰਜਾਬ"], ["PB", "পাঞ্জাব"], ["PB", "પંજાબ"], ["PB", "பஞ்சாப்"], ["PB", "పంజాబ్"],
  ["WB", "পশ্চিমবঙ্গ"], ["WB", "পশ্চিম বাংলা"], ["WB", "পশ্চিমবংগ"], ["WB", "ପଶ୍ଚିମବଙ୍ଗ"], ["WB", "પશ્ચિમ બંગાળ"], ["WB", "ਪੱਛਮੀ ਬੰਗਾਲ"], ["WB", "పశ్చిమ బెంగాల్"], ["WB", "ಪಶ್ಚಿಮ ಬಂಗಾಳ"], ["WB", "പശ്ചിമ ബംഗാൾ"], ["WB", "மேற்கு வங்காளம்"],
  ["OD", "ଓଡ଼ିଶା"], ["OD", "ଓଡିଶା"], ["OD", "ওড়িশা"], ["OD", "ఒడిశా"], ["OD", "ஒடிசா"],
  ["AS", "অসম"], ["AS", "আসাম"], ["AS", "அசாம்"], ["AS", "ఆసాం"],
  ["UP", "উত্তর প্রদেশ"], ["UP", "ઉત્તર પ્રદેશ"], ["UP", "உத்தரப் பிரதேசம்"], ["UP", "ఉత్తర ప్రదేశ్"], ["UP", "ಉತ್ತರ ಪ್ರದೇಶ"], ["UP", "ਉੱਤਰ ਪ੍ਰਦੇਸ਼"],
  ["RJ", "રાજસ્થાન"], ["RJ", "রাজস্থান"], ["RJ", "ராஜஸ்தான்"], ["RJ", "రాజస్థాన్"], ["RJ", "ਰਾਜਸਥਾਨ"],
  ["DL", "দিল্লি"], ["DL", "દિલ્હી"], ["DL", "டெல்லி"], ["DL", "ఢిల్లీ"], ["DL", "ದೆಹಲಿ"], ["DL", "ഡൽഹി"], ["DL", "ਦਿੱਲੀ"], ["DL", "ଦିଲ୍ଲୀ"],
  ["BR", "বিহার"], ["BR", "બિહાર"], ["BR", "பீகார்"], ["BR", "బీహార్"], ["BR", "ਬਿਹਾਰ"],
  ["HR", "ਹਰਿਆਣਾ"], ["HR", "হরিয়ানা"], ["HR", "હરિયાણા"], ["MP", "মধ্যপ্রদেশ"], ["MP", "મધ્ય પ્રદેશ"], ["MP", "மத்தியப் பிரதேசம்"], ["MP", "మధ్య ప్రదేశ్"],
  ["GA", "গোয়া"], ["GA", "ગોવા"], ["GA", "கோவா"], ["GA", "గోవా"], ["GA", "ಗೋವಾ"], ["GA", "ഗോവ"], ["GA", "ਗੋਆ"],
  ["PY", "புதுச்சேரி"], ["PY", "పుదుచ్చేరి"], ["PY", "പുതുച്ചേരി"], ["JH", "ঝাড়খণ্ড"], ["JH", "ଝାଡ଼ଖଣ୍ଡ"], ["TR", "ত্রিপুরা"], ["MN", "মণিপুর"], ["ML", "মেঘালয়"], ["SK", "সিকিম"],
  ["CG", "ଛତିଶଗଡ଼"], ["UK", "উত্তরাখণ্ড"], ["JK", "ਜੰਮੂ ਅਤੇ ਕਸ਼ਮੀਰ"], ["JK", "জম্মু ও কাশ্মীর"], ["HP", "ਹਿਮਾਚਲ ਪ੍ਰਦੇਸ਼"],
];

describe("the table", () => {
  test("no two states share a key", () => {
    expect(TABLE_PROBLEMS).toEqual([]);
  });
  test("the English name of all 36 is heard", () => {
    for (const code of STATE_CODES) expect([code, hearState(EN[code])]).toEqual([code, code]);
  });
  test("the Hindi name of all 36 is heard, in every spelling listed", () => {
    const missed = Object.entries(HI).flatMap(([code, names]) => names.filter((n) => hearState(n) !== code).map((n) => `${code} ${n} -> ${hearState(n)} [${loose(n)} | ${firm(n)}]`));
    expect(missed).toEqual([]);
  });
  test("names in the other eight scripts are heard", () => {
    const missed = OTHER.filter(([code, n]) => hearState(n) !== code).map(([code, n]) => `${code} ${n} -> ${hearState(n)} [${roman(n.replace(/\s/g, ""))} | ${loose(n)}]`);
    expect(missed).toEqual([]);
  });
});

describe("hearState", () => {
  const cases: [string, string | null][] = [
    ["Tamil Nadu", "TN"], ["tamilnadu", "TN"], ["I work from Tamil Nadu", "TN"], ["हम तमिलनाडु से हैं", "TN"], ["நான் தமிழ்நாட்டில் இருக்கிறேன்", "TN"], ["ഞാൻ കേരളത്തിൽ നിന്നാണ്", null], // Kerala with a Malayalam ending: the name is too short to trust with an ending, so the list is shown
    ["Orissa", "OD"], ["Pondicherry", "PY"], ["Pondy", "PY"], ["Uttaranchal", "UK"], ["Bombay", "MH"], ["Hyderabad", "TS"], ["हैदराबाद", "TS"], ["Tiruppur", "TN"], ["मुंबई", "MH"], ["सूरत से", "GJ"],
    ["UP", "UP"], ["यूपी से", "UP"], ["MP", "MP"], ["एमपी", "MP"], ["AP", "AP"], ["TN", "TN"], ["J and K", "JK"], ["J&K", "JK"], ["HP", "HP"],
    ["UK", null], // also a country: the list is shown
    ["we set it up two years ago in a small unit", null], // "up" is an ordinary word in a long answer
    ["Pune, Maharashtra", "MH"], ["Hyderabad Telangana", "TS"], ["Noida, near Delhi", null], ["Delhi and Haryana", null], ["Punjab or Haryana", null],
    ["Andhra Pradesh", "AP"], ["Madhya Pradesh", "MP"], ["Uttar Pradesh", "UP"], ["Himachal", "HP"], ["Pradesh", null], ["Uttar", null],
    ["Bengal", "WB"], ["West Bengal", "WB"], ["Kashmir", "JK"], ["Daman", "DH"], ["Goa", "GA"], ["गोवा से", "GA"],
    ["उसको बाहर भेजते हैं", null], // "ko" has Goa's sounds, "bahar" has Bihar's: neither may match
    ["हाँ", null], ["नहीं", null], ["pata nahi", null], ["I don't know", null], ["skip", null], ["", null], ["india", null], ["bharat", null], ["केला", null], ["करेला", null],
    ["ನಾನು ಕರ್ನಾಟಕದಿಂದ", "KA"], ["મારું કામ ગુજરાતમાં છે", "GJ"], ["मी महाराष्ट्रात आहे", "MH"], ["I am Gujarati but I work in Mumbai", "MH"], ["Bengali", null], ["Punjabi", null], ["telephone", null], ["maharaja", null], ["karnatak sangeet", "KA"],
    ["girl", null], ["beer", null], ["desh", null], ["the state is Kerala", "KL"], ["Kerala state", "KL"], ["केरल राज्य", "KL"],
    // a short town name must be said letter for letter: these ordinary words have the sounds of Pune, Kochi, Chennai, Cochin, Madras, Panaji and Assam
    ["phone", null], ["mera phone", null], ["khushi", null], ["खुशी", null], ["चीनी", null], ["cheeni", null], ["cousin", null], ["madrasa", null], ["आसान है", null], ["aasan", null], ["go a", null],
    ["Pune", "MH"], ["पुणे से", "MH"], ["Kochi", "KL"], ["कोच्चि", "KL"], ["Chennai", "TN"], ["चेन्नई", "TN"], ["சென்னை", "TN"], ["Surat", "GJ"], ["સુરત", "GJ"], ["Kolkata", "WB"], ["কলকাতা", "WB"], ["Lucknow", "UP"], ["लखनऊ", "UP"],
    ["Bengaluru", "KA"], ["ಬೆಂಗಳೂರು", "KA"], ["Port Blair", "AN"], ["అస్సాం", "AS"], ["ಅಸ್ಸಾಂ", "AS"], ["नई दिल्ली", "DL"], ["New Delhi", "DL"],
    // a "no" beside the name: it may be the place they are NOT in, so nothing is read
    ["Goa nahi", null], ["not Delhi", null], ["दिल्ली नहीं", null], ["नहीं, तमिलनाडु", null],
    ["pata nahi, Delhi", null], ["not sure, maybe Delhi", null], ["Delhi, I think", "DL"],
  ];
  for (const [said, want] of cases) test(`${JSON.stringify(said)} -> ${want}`, () => expect(hearState(said)).toBe(want));
});

describe("hearYesNo", () => {
  const cases: [string, string, boolean | null][] = [
    ["yes", "en-IN", true], ["Yes, we do", "en-IN", true], ["yeah", "en-IN", true], ["no", "en-IN", false], ["not yet", "en-IN", false], ["No, not yet", "en-IN", false], ["never", "en-IN", false],
    ["हाँ", "hi-IN", true], ["हां जी", "hi-IN", true], ["जी", "hi-IN", true], ["जी हाँ", "hi-IN", true], ["haan karte hain", "hi-IN", true], ["बिल्कुल", "hi-IN", true],
    ["नहीं", "hi-IN", false], ["जी नहीं", "hi-IN", false], ["अभी नहीं", "hi-IN", false], ["abhi nahi", "hi-IN", false], ["नहीं करते", "hi-IN", false], ["ना", "hi-IN", false],
    ["करते हैं ना", "hi-IN", null], // "na" at the end is a tag in Hindi: not a no, and nothing else says yes
    ["हाँ करते हैं ना", "hi-IN", true],
    ["हाँ नहीं", "hi-IN", null], ["yes and no", "en-IN", null], ["export karte hain", "hi-IN", null], ["maybe", "en-IN", null], ["तमिलनाडु", "hi-IN", null], ["", "", null],
    ["हो", "mr-IN", true], ["होय", "mr-IN", true], ["नाही", "mr-IN", false], ["अजून नाही", "mr-IN", false], ["हो", "hi-IN", null],
    ["হ্যাঁ", "bn-IN", true], ["না", "bn-IN", false], ["করি না", "bn-IN", false], ["এখনো না", "bn-IN", false],
    ["ஆம்", "ta-IN", true], ["ஆமா", "ta-IN", true], ["இல்லை", "ta-IN", false], ["இன்னும் இல்லை", "ta-IN", false], ["I am exporting", "en-IN", null], // "am" is yes only in Tamil
    ["అవును", "te-IN", true], ["లేదు", "te-IN", false], ["ఇంకా లేదు", "te-IN", false],
    ["ಹೌದು", "kn-IN", true], ["ಇಲ್ಲ", "kn-IN", false], ["അതെ", "ml-IN", true], ["ഇല്ല", "ml-IN", false],
    // not sure is not a no, though the words carry one: the choices are shown instead
    ["not sure", "en-IN", null], ["I am not sure", "en-IN", null], ["I do not know", "en-IN", null], ["no idea", "en-IN", null], ["pata nahi", "hi-IN", null], ["पता नहीं", "hi-IN", null], ["मालूम नहीं", "hi-IN", null], ["शायद", "hi-IN", null],
    ["ok", "en-IN", null], ["okay", "en-IN", null], // heard the question; not an answer to it
    ["હા", "gu-IN", true], ["ના", "gu-IN", false], ["નથી", "gu-IN", false], ["ਹਾਂ ਜੀ", "pa-IN", true], ["ਨਹੀਂ", "pa-IN", false], ["ହଁ", "od-IN", true], ["ନା", "od-IN", false], ["হয়", "as-IN", true], ["নহয়", "as-IN", false],
  ];
  for (const [said, lang, want] of cases) test(`${JSON.stringify(said)} (${lang}) -> ${want}`, () => expect(hearYesNo(said, lang)).toBe(want));
});

// Found by running word lists (English, Hindi, Bengali, Telugu, Gujarati) through the matcher: ordinary words
// that have a place's sounds. None of them may be read as a place.
describe("ordinary words are not places", () => {
  const not: string[] = [
    // English words with a place's rough key: Dilli, Delhi (as Tamil writes it), Mysore, Indore, Guntur, Orissa, Benares, Jharkhand
    "daily", "we work daily", "delay", "no delay", "tile", "tiles", "measure", "endure", "contour", "ores", "binaries", "stagnant", "cashmere",
    // English words that begin like a place: Pondy, Dimapur, Bengal, Mysore, Daman. English joins no ending to a name.
    "funding", "founder", "I am the founder", "foundation", "bounty", "ponder", "temporary", "temporarily closed", "pinnacle", "measurement", "damnation",
    // "up" and "ap" as ordinary words
    "speak up", "what's up", "hurry up please", "I give up", "we set up", "aap kaun", "aap boliye", "आप बताइए", "आप",
    // Hindi: if; passes; got it for someone; worry; having drunk; carts
    "अगर", "अगर बाद में बताऊँ", "गुजरता है", "समय गुज़ारते हैं", "दिलाया", "लाइसेंस दिलाई", "फ़िक्र", "फ़िक्र मत करो", "पीकर", "ठेले पर",
    // Bengali "gave"; Telugu "received"; Gujarati "Gujaratis"
    "দিলে", "పొందిన", "పొంది", "ગુજરાતીઓ",
  ];
  for (const said of not) test(`${JSON.stringify(said)} -> null`, () => expect(statesIn(said)).toEqual([]));

  const still: [string, string][] = [
    // the same places, said: the stricter reading must not lose them
    ["Delhi", "DL"], ["Dilli", "DL"], ["dilli se", "DL"], ["दिल्ली", "DL"], ["দিল্লি", "DL"], ["દિલ્હી", "DL"], ["ਦਿੱਲੀ", "DL"], ["டெல்லி", "DL"], ["Mysore", "KA"], ["Indore", "MP"], ["Guntur", "AP"],
    ["आगरा", "UP"], ["आगरा से", "UP"], ["Agra", "UP"], ["गुजरात", "GJ"], ["गुजरात से", "GJ"], ["बिहार", "BR"], ["பீகார்", "BR"], ["Pondy", "PY"], ["Dimapur", "NL"],
    // Bangalore is in Karnataka, however it is written: it must never be left for "Bengal" to pick up
    ["बैंगलोर", "KA"], ["बंगलौर से", "KA"], ["Bangalore", "KA"], ["Banglore", "KA"], ["બેંગ્લોર", "KA"],
    // common misspellings in Latin letters still pass
    ["Maharastra", "MH"], ["Uttrakhand", "UK"], ["Hydrabad", "TS"], ["Karnatka", "KA"], ["Rajastan", "RJ"], ["Gujrat", "GJ"], ["Jharkand", "JH"], ["Tamilnadu", "TN"],
    // the short forms: alone, or in capitals inside a short answer
    ["up", "UP"], ["Up.", "UP"], ["I am from UP", "UP"], ["U.P.", "UP"], ["UP se", "UP"], ["MP se hoon", "MP"], ["यूपी", "UP"],
    // a joiner inside a word does not cut it in two
    ["ಗುಜರಾತ್\u200cನಲ್ಲಿ", "GJ"],
  ];
  for (const [said, want] of still) test(`${JSON.stringify(said)} -> ${want}`, () => expect(hearState(said)).toBe(want));
});

describe("yes and no words that are another language's ordinary words", () => {
  const cases: [string, string, boolean | null][] = [
    ["आते हैं", "hi-IN", null], // "they come": the sounds of Malayalam "അതെ" (yes)
    ["ऑर्डर आते हैं", "hi-IN", null], ["ate", "en-IN", null], ["അതെ", "ml-IN", true],
    ["या", "hi-IN", null], ["दुबई या नेपाल", "hi-IN", null], // "or" in Hindi
    ["যা", "bn-IN", null], ["ya", "en-IN", true], ["ya", "hi-IN", null],
    ["নথি", "bn-IN", null], // "document" in Bengali: the sounds of Gujarati "નથી" (no)
    ["নথি আছে", "bn-IN", null], ["નથી", "gu-IN", false],
    ["নোট", "bn-IN", null], ["नोट कर लो", "hi-IN", null], // "note"
    ["রুগ্\u200cণ", "bn-IN", null], // a joiner inside a word must not leave a stray letter that reads as "na"
    // a question is not an answer: the page's own question, said back, holds "already"
    ["Do you already sell to customers outside India?", "en-IN", null], ["already? what does that mean", "en-IN", null], ["बाहर मतलब? हाँ या ना?", "hi-IN", null], ["Already.", "en-IN", true], ["Yes, already", "en-IN", true],
  ];
  for (const [said, lang, want] of cases) test(`${JSON.stringify(said)} (${lang}) -> ${want}`, () => expect(hearYesNo(said, lang)).toBe(want));
});

describe("the state box", () => {
  const label = (c: string) => EN[c];
  const cases: [string, string[]][] = [
    ["tam", ["TN"]], ["tn", ["TN"]], ["up", ["UP"]], ["mp", ["MP"]], ["ap", ["AP"]], ["orissa", ["OD"]], ["pondi", ["PY"]], ["pondy", ["PY"]], ["uttaranchal", ["UK"]],
["j&k", ["JK"]], ["J & K", ["JK"]], ["u.p.", ["UP"]], ["jk", ["JK"]],
    ["ut", ["UP", "UK"]], ["pradesh", ["AP", "AR", "HP", "MP", "UP"]], ["surat", ["GJ"]], ["तमिल", ["TN"]], ["zz", []], ["", []],
  ];
  for (const [typed, want] of cases) test(`${JSON.stringify(typed)} -> ${want.join(",")}`, () => expect(filterStates(typed, label)).toEqual(want));
  test("every state is found by the first three letters of its name", () => {
    for (const code of STATE_CODES) expect(filterStates(EN[code].slice(0, 3), label)).toContain(code);
  });
});

test("the codes here are the machine's codes", async () => {
  const { STATES } = await import("./flow");
  expect([...STATE_CODES]).toEqual([...STATES]);
});

test("romanising", () => {
  expect(roman("तमिलनाडु")).toBe("tamilanadu");
  expect(plain("नहीं")).toBe("nahin");
  expect(plain("haan")).toBe("han");
  expect(loose("Tamil Nadu")).toBe(loose("தமிழ்நாடு"));
  expect(statesIn("Delhi and Haryana").sort()).toEqual(["DL", "HR"]);
});
