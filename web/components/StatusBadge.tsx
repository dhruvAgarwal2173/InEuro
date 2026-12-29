import type { Status } from "@/lib/catalog";

const tone: Record<Status, string> = {
  active: "bg-ok-bg text-ok",
  expiring: "bg-warn-bg text-warn",
  expired: "bg-off-bg text-off",
  announced: "bg-info-bg text-info",
};

export default function StatusBadge({ status, label }: { status: Status; label: string }) {
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-sm font-semibold ${tone[status]}`}>
      <span aria-hidden="true" className="size-2 rounded-full bg-current" />
      {label}
    </span>
  );
}
