import type { Status } from "@/lib/catalog";

const tone: Record<Status, string> = {
  active: "bg-ok-bg text-ok",
  expiring: "bg-warn-bg text-warn",
  expired: "bg-off-bg text-off",
  announced: "bg-info-bg text-info",
};

// Four tones and four shapes, always beside the words: the status never rests on colour alone.
const dot: Record<Status, string> = {
  active: "rounded-full bg-current",
  expiring: "rotate-45 rounded-[2px] bg-current",
  expired: "rounded-full ring-2 ring-inset ring-current",
  announced: "rounded-[2px] bg-current",
};

export default function StatusBadge({ status, label }: { status: Status; label: string }) {
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-sm font-semibold ${tone[status]}`}>
      <span aria-hidden="true" className={`size-2 shrink-0 ${dot[status]}`} />
      {label}
    </span>
  );
}
