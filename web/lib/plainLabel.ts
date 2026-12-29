// Tariff wording for one kind of a product, said the way a person would.
// "Of cotton" is "Made of cotton"; a bare "Other" says what it is other than.
// `others` are the labels shown beside it, so "Other" can name them.
export function plainLabel(label: string, others: string[] = []): string {
  let l = String(label ?? "").trim();
  // "Other: Of cotton" is just "Of cotton" inside an "Other" group
  while (/^others?\s*:\s*\S/i.test(l)) l = l.replace(/^others?\s*:\s*/i, "");
  const of = /^of\s+(.+)$/i.exec(l);
  if (of) {
    const what = of[1].trim();
    if (/^other textile materials$/i.test(what)) return "Made of another fabric, such as polyester or a blend";
    if (/^other\s+/i.test(what)) return `Made of another ${what.replace(/^other\s+/i, "").replace(/materials$/i, "material")}`;
    if (/^others?$/i.test(what)) return anyOther(others, label);
    return `Made of ${what}`;
  }
  if (/^others?\.?$/i.test(l)) return anyOther(others, label);
  return l;
}

function anyOther(others: string[], self: string): string {
  const named = others
    .filter((o) => o !== self && !/^(of\s+)?others?\b/i.test(o.replace(/^others?\s*:\s*/i, "").trim()))
    .map((o) => plainLabel(o).replace(/^Made of /, "").toLowerCase())
    .slice(0, 2);
  return named.length ? `Any other kind (not ${named.join(" or ")})` : "Any other kind";
}
