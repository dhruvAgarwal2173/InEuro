"use client";

import { useState } from "react";
import { COMMON_STATES } from "@/lib/flow";
import { filterStates } from "@/lib/hear";

const SHOWN = 8;

export interface StateText {
  statePlaceholder: string;
  stateOften: string;
  stateCount: string;
  stateNoMatch: string;
  states: Record<string, string>;
}

// The state question: a box that filters all 36 states and union territories as you type
// (docs/FLOW.md 2.12). With the box empty it offers the few states most people pick.
// The list is drawn in the page under the box, so nothing floats over the rest of the screen.
// What is typed lives here: it is a widget, not part of the flow. Picking sends one answer up.
export default function StatePicker({
  t,
  labelledBy,
  current,
  onPick,
}: {
  t: StateText;
  /** the id of the question's heading */
  labelledBy: string;
  /** the state already chosen, when the answer is being changed */
  current?: string;
  onPick: (state: string) => void;
}) {
  const [text, setText] = useState("");
  const [active, setActive] = useState(-1); // which option the arrow keys are on; -1 is none
  const name = (code: string) => t.states[code] ?? code;
  const typed = text.trim() !== "";
  const options = typed ? filterStates(text, name).slice(0, SHOWN) : [...COMMON_STATES];
  const at = Math.min(active, options.length - 1);

  const move = (to: number) => {
    setActive(to);
    document.getElementById(`state-opt-${options[to]}`)?.scrollIntoView({ block: "nearest" });
  };

  return (
    <div data-state-picker>
      <input
        type="text"
        role="combobox"
        aria-labelledby={labelledBy}
        aria-controls="state-list"
        aria-expanded={options.length > 0}
        aria-autocomplete="list"
        aria-activedescendant={at >= 0 ? `state-opt-${options[at]}` : undefined}
        value={text}
        placeholder={t.statePlaceholder}
        autoComplete="off"
        autoCorrect="off"
        spellCheck={false}
        enterKeyHint="done"
        // On a phone the keyboard takes the lower half of the screen. The box goes to the top first, so the
        // matches under it stay above the keyboard. Not with a mouse: nothing covers the list there.
        onFocus={(e) => {
          if (matchMedia("(pointer: coarse)").matches) e.currentTarget.scrollIntoView({ block: "start" });
        }}
        onChange={(e) => {
          setText(e.target.value.slice(0, 40));
          setActive(e.target.value.trim() ? 0 : -1); // typing puts the keys on the best match; an empty box has none
        }}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing) return; // a keyboard still building a letter owns its keys
          const n = options.length;
          if (e.key === "ArrowDown" && n) {
            e.preventDefault();
            move(at < 0 ? 0 : (at + 1) % n);
          } else if (e.key === "ArrowUp" && n) {
            e.preventDefault();
            move(at <= 0 ? n - 1 : at - 1);
          } else if (e.key === "Home" && n && at >= 0) {
            e.preventDefault();
            move(0);
          } else if (e.key === "End" && n && at >= 0) {
            e.preventDefault();
            move(n - 1);
          } else if (e.key === "Enter") {
            e.preventDefault();
            if (at >= 0) onPick(options[at]);
          } else if (e.key === "Escape" && text) {
            e.preventDefault();
            setText("");
            setActive(-1);
          }
        }}
        className="block min-h-12 w-full scroll-mt-3 rounded-2xl border-[1.5px] border-edge bg-surface px-4 text-lg text-ink placeholder:text-muted focus:border-accent"
      />

      <p className="mt-3 min-h-6 text-sm text-muted" data-state-note>
        {!typed ? t.stateOften : ""}
        <span role="status" data-state-status>
          {!typed ? "" : options.length ? t.stateCount.replace("{n}", String(options.length)) : t.stateNoMatch.replace("{text}", text.trim())}
        </span>
      </p>

      {/* the few suggestions sit two to a row, so all of them and "Skip" fit on a phone screen; matches for typed text get a row each */}
      <ul id="state-list" role="listbox" aria-labelledby={labelledBy} className={`mt-1 grid gap-2 ${typed ? "" : "grid-cols-2"}`}>
        {options.map((code, i) => (
          <li
            key={code}
            id={`state-opt-${code}`}
            role="option"
            aria-selected={i === at}
            data-state={code}
            // the press must not take focus from the box: a phone would close its keyboard and move the list under the finger
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => onPick(code)}
            className={`flex min-h-12 cursor-pointer items-center justify-between gap-3 rounded-2xl border-[1.5px] px-4 py-2 font-semibold hover:border-accent ${i === at ? "border-accent bg-tint text-tint-ink" : "border-edge bg-surface"}`}
          >
            <span>{name(code)}</span>
            {code === current && (
              <svg aria-hidden="true" viewBox="0 0 24 24" className="size-5 shrink-0 text-accent" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round">
                <path d="M5 12l5 5 9-10" />
              </svg>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
