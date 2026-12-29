// Large euro amounts in words a reader can hold: "€749 million", "€10 billion".
export function euros(n: number, locale: string, t: { million: string; billion: string; under: string }): string {
  const f = (v: number, d: number) => new Intl.NumberFormat(locale, { maximumFractionDigits: d }).format(v);
  if (n >= 1e9) return `€${f(n / 1e9, n >= 1e10 ? 0 : 1)} ${t.billion}`;
  if (n >= 1e6) return `€${f(n / 1e6, n >= 1e7 ? 0 : 1)} ${t.million}`;
  return t.under;
}

/** "12%", or "5–8%" when a product's lines pay different rates. */
export function dutyRange(lo: number, hi: number, locale: string): string {
  const f = (v: number) => new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(v);
  return lo === hi ? `${f(hi)}%` : `${f(lo)}–${f(hi)}%`;
}
