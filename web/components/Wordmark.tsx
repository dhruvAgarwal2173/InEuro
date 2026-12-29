// The InEuro logo, drawn as shapes: it needs no font, cannot flash or shift, and is the same in every language.
// The name is never translated (dictionaries: appName).

/** The tile: goods leave India (the marigold dot) and land in Europe (the ring). */
export function Mark({ className = "size-[1.875rem]" }: { className?: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 32 32" className={`shrink-0 ${className}`}>
      <rect width="32" height="32" rx="9.5" fill="var(--mark)" />
      <path d="M11.9 16.3C13 13.3 15 11.4 17.9 10.5" fill="none" stroke="#fff" strokeWidth="2.7" strokeLinecap="round" />
      <circle cx="10" cy="22" r="4.3" fill="#ffc247" />
      <circle cx="22.4" cy="9.6" r="3.5" fill="none" stroke="#fff" strokeWidth="2.7" />
    </svg>
  );
}

/** The name, cut from the display face's own outlines. "In" takes the brand colour, "Euro" the text colour. */
export function Wordmark({ label, className = "h-[1.0625rem]" }: { label: string; className?: string }) {
  return (
    <svg role="img" aria-label={label} viewBox="0 -65 295 67" className={`w-auto shrink-0 ${className}`}>
      <path fill="var(--wordmark-in)" d="M23.4 0H5.2V-63.9H23.4ZM64.4 0V-28.3Q64.4 -30.7 63.8 -32.4Q63.2 -34.1 61.9 -35Q60.5 -35.9 58 -35.9Q56.2 -35.9 54.8 -35.2Q53.3 -34.6 52.3 -33.5Q51.2 -32.4 50.7 -31.1L48 -38.4H50.8Q51.5 -41.8 53.3 -44.5Q55.1 -47.2 58.3 -48.9Q61.5 -50.5 66.4 -50.5Q71.8 -50.5 75.3 -48.4Q78.8 -46.2 80.4 -42Q82.1 -37.8 82.1 -31.4V0ZM33.1 0V-49.2H50.8L50.2 -36.6L50.9 -34.8V0Z" />
      <path fill="currentColor" d="M91.6 0V-63.9H109.2V0ZM96.8 0V-15.1H138V0ZM102 -25.2V-39.6H136.7V-25.2ZM96.8 -49V-63.9H137.5V-49ZM163.4 -49.2V-21Q163.4 -18.6 163.9 -16.9Q164.5 -15.2 165.9 -14.3Q167.3 -13.4 169.7 -13.4Q171.6 -13.4 173 -14.1Q174.5 -14.7 175.5 -15.8Q176.5 -16.9 177.1 -18.2L179.8 -10.9H177Q176.2 -7.5 174.4 -4.8Q172.7 -2 169.5 -0.4Q166.4 1.2 161.4 1.2Q156 1.2 152.5 -0.9Q149 -3 147.3 -7.2Q145.7 -11.5 145.7 -17.9V-49.2ZM194.6 -49.2V0H177L177.6 -12.7L176.9 -14.5V-49.2ZM221.3 -26.8 216.2 -36.8H220.3Q221.3 -43 224.7 -46.5Q228.1 -50.1 234.5 -50.1Q235.4 -50.1 236.2 -50Q237.1 -49.9 237.9 -49.7L238.7 -31.7Q237.7 -31.9 236.3 -32Q235 -32.1 233.7 -32.1Q229 -32.1 225.9 -30.7Q222.8 -29.2 221.3 -26.8ZM203.8 0V-49.2H220.3L219.6 -33H221.5V0ZM267.2 1.5Q254.8 1.5 248.6 -4.5Q242.3 -10.6 242.3 -21.2V-27.5Q242.3 -38.5 248.6 -44.6Q254.9 -50.8 267.2 -50.8Q279.6 -50.8 285.8 -44.6Q292.1 -38.5 292.1 -27.5V-21.2Q292.1 -10.6 285.9 -4.5Q279.6 1.5 267.2 1.5ZM267.2 -12.4Q270.8 -12.4 272.6 -14.5Q274.4 -16.7 274.4 -20.6V-28.2Q274.4 -32.5 272.6 -34.7Q270.8 -36.9 267.2 -36.9Q263.7 -36.9 261.9 -34.7Q260 -32.5 260 -28.2V-20.6Q260 -16.7 261.9 -14.5Q263.7 -12.4 267.2 -12.4Z" />
    </svg>
  );
}
