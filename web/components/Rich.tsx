import type { ReactNode } from "react";

// Words the reader has to find on a government screen stand out from the sentence around them:
// anything the catalogue puts in double quotes, and the button or menu named after an instruction
// such as "click" or "select" (recognised by its capital letters). So do the figures a reader
// will want to find again: amounts of money and percentages.
const NAMED = /"[^"\n]{1,80}"|“[^”\n]{1,80}”|(?:Rs\.?|₹|रु\.?|रुपये)\s?[\d,]+(?:\.\d+)?(?:\s(?:lakh|crore|लाख|करोड़))?|\b\d+(?:\.\d+)?\s?%|\b(?:[Cc]lick(?: on)?|[Tt]ap|[Pp]ress|[Ss]elect|[Cc]hoose|[Tt]ick|[Oo]pen|[Gg]o to|[Ee]nter|[Tt]ype) ((?:[A-Z][\w/&'-]*)(?: (?:[A-Z0-9][\w/&'-]*|of|and|for|to|in|&))*)/g;
export function Rich({ text }: { text: string }) {
  const out: ReactNode[] = [];
  let last = 0;
  for (const m of text.matchAll(NAMED)) {
    const named = (m[1] ?? m[0]).replace(/(?: (?:of|and|for|to|in|&))+$/, ""); // a joining word at the end is not part of the name
    const at = m.index + m[0].length - (m[1] ?? m[0]).length;
    out.push(<Linked key={"t" + at} text={text.slice(last, at)} />, <strong key={at} className="font-semibold text-ink">{named}</strong>);
    last = at + named.length;
  }
  out.push(<Linked key="end" text={text.slice(last)} />);
  return <>{out}</>;
}

// Official websites that steps refer to by name. Addresses opened and checked on 28 Dec 2026;
// the ECGC address is the one its own scheme page cites.
const SITES: [RegExp, string][] = [
  [/\bICEGATE\b/, "https://www.icegate.gov.in/"],
  [/\bDGFT (?:portal|website|Customer Portal)\b/, "https://www.dgft.gov.in/CP/"],
  [/\bTrade Connect(?: ePlatform)?\b/, "https://www.trade.gov.in/"],
  [/\bZED portal\b/, "https://zed.msme.gov.in/"],
  [/\bECGC portal\b/, "https://main.ecgc.in/"],
];
const DOMAIN = /\b(?:[a-z0-9-]+\.)+(?:gov\.in|org|in)\b(?:\/[^\s),;]*)?/;
const outside = "text-accent underline underline-offset-4";

// Turns a written web address into a link; with `names`, also the first mention of a known official website.
export function Linked({ text, names = false }: { text: string; names?: boolean }) {
  const found: { at: number; len: number; href: string }[] = [];
  const all = new RegExp(DOMAIN.source, "g");
  for (const m of text.matchAll(all)) found.push({ at: m.index, len: m[0].length, href: "https://" + m[0] });
  if (names)
    for (const [re, href] of SITES) {
      const m = re.exec(text);
      if (m && !found.some((f) => m.index < f.at + f.len && f.at < m.index + m[0].length)) found.push({ at: m.index, len: m[0].length, href });
    }
  if (!found.length) return <>{text}</>;
  found.sort((a, b) => a.at - b.at);
  const out: ReactNode[] = [];
  let last = 0;
  for (const f of found) {
    out.push(
      text.slice(last, f.at),
      <a key={f.at} href={f.href} target="_blank" rel="noopener noreferrer" className={outside}>
        {text.slice(f.at, f.at + f.len)}
      </a>,
    );
    last = f.at + f.len;
  }
  out.push(text.slice(last));
  return <>{out}</>;
}
