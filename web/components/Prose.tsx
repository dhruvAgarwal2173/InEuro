import type { ReactNode } from "react";
import { Rich } from "@/components/Rich";

// Long catalogue text, laid out so it can be taken in a piece at a time instead of as one block:
// the first sentence stands alone as the gist, the rest become a short list, and anything beyond
// the first few points waits behind "Read more". Nothing is cut: every sentence is still there.
//
// Works on the text as stored, in any language, so translations need no special markup.

// A full stop after one of these is not the end of a sentence.
const ABBREVIATIONS = /(?:\b(?:No|Nos|Rs|Vol|Dr|Mr|Mrs|Ms|Sr|Jr|St|Ltd|Co|vs|viz|etc|para|paras|Sl|Art|Sec|approx|incl|e\.g|i\.e)|\b[A-Z])\.$/;

export function sentences(paragraph: string): string[] {
  const parts = paragraph.split(/(?<=[.!?।])\s+(?=["“(\[A-Z0-9\u0900-\u0DFF])/);
  const out: string[] = [];
  for (const part of parts) {
    const prev = out[out.length - 1];
    if (prev !== undefined && ABBREVIATIONS.test(prev)) out[out.length - 1] = prev + " " + part;
    else out.push(part);
  }
  return out.map((x) => x.trim()).filter(Boolean);
}

type Piece = { kind: "point"; text: string } | { kind: "numbered"; items: string[] } | { kind: "group"; title: string; items: string[] };

function pieces(text: string): Piece[] {
  const out: Piece[] = [];
  for (const line of text.split(/\n+/)) {
    const t = line.trim();
    if (!t) continue;
    const numbered = /^\d+[.)]\s+(.*)$/.exec(t);
    if (numbered) {
      const last = out[out.length - 1];
      if (last?.kind === "numbered") last.items.push(numbered[1]);
      else out.push({ kind: "numbered", items: [numbered[1]] });
      continue;
    }
    const bullet = /^[-•]\s+(.*)$/.exec(t);
    const last = out[out.length - 1];
    // "Not eligible:" followed by dashed lines is one group: the heading keeps its items
    if (bullet && last?.kind === "group") {
      last.items.push(bullet[1]);
      continue;
    }
    if (!bullet && /[:：]$/.test(t) && t.length < 140) {
      out.push({ kind: "group", title: t, items: [] });
      continue;
    }
    for (const s of sentences(bullet ? bullet[1] : t)) out.push({ kind: "point", text: s });
  }
  return out;
}

function List({ items }: { items: Piece[] }) {
  // consecutive points share one bulleted list; a numbered run keeps its numbers
  const groups: ReactNode[] = [];
  let run: string[] = [];
  const flush = () => {
    if (!run.length) return;
    groups.push(
      <ul key={groups.length} className="list-disc space-y-2 pl-5 marker:text-accent">
        {run.map((x, i) => (
          <li key={i}>
            <Rich text={x} />
          </li>
        ))}
      </ul>,
    );
    run = [];
  };
  for (const p of items) {
    if (p.kind === "point") run.push(p.text);
    else if (p.kind === "group") {
      flush();
      groups.push(
        <div key={groups.length}>
          <p className="font-semibold">
            <Rich text={p.title} />
          </p>
          {p.items.length > 0 && (
            <ul className="mt-1.5 list-disc space-y-1.5 pl-5 marker:text-accent">
              {p.items.map((x, i) => (
                <li key={i}>
                  <Rich text={x} />
                </li>
              ))}
            </ul>
          )}
        </div>,
      );
    } else {
      flush();
      groups.push(
        <ol key={groups.length} className="list-decimal space-y-2 pl-6 marker:font-semibold marker:text-accent">
          {p.items.map((x, i) => (
            <li key={i}>
              <Rich text={x} />
            </li>
          ))}
        </ol>,
      );
    }
  }
  flush();
  return <div className="space-y-3">{groups}</div>;
}

/**
 * show: how many points stay visible after the lead sentence; the rest go behind `more`.
 * Leave `more` out to show everything.
 */
export default function Prose({ text, show = 3, more, className = "" }: { text: string; show?: number; more?: string; className?: string }) {
  const all = pieces(text);
  if (!all.length) return null;
  const [first, ...rest] = all;
  const lead = first.kind === "point" ? first.text : null;
  const body = lead ? rest : all;
  const visible = more ? body.slice(0, show) : body;
  const hidden = more ? body.slice(show) : [];
  // one hidden point is not worth a control: show it
  const tuck = hidden.length > 1;
  return (
    <div className={`space-y-3 ${className}`} data-prose>
      {lead && (
        <p className={body.length ? "font-medium" : ""}>
          <Rich text={lead} />
        </p>
      )}
      {(tuck ? visible : body).length > 0 && <List items={tuck ? visible : body} />}
      {tuck && (
        <details className="group">
          <summary className="inline-flex min-h-11 cursor-pointer list-none items-center gap-1.5 font-semibold text-accent underline underline-offset-4 [&::-webkit-details-marker]:hidden group-open:hidden">
            {more} ({hidden.length})
          </summary>
          <List items={hidden} />
        </details>
      )}
    </div>
  );
}
