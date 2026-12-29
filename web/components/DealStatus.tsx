import type { Dictionary } from "@/dictionaries/en";
import type { Deal } from "@/lib/catalog";

// Says at a glance whether a deal can be used today. Shape and words carry it, not colour alone.
export default function DealStatus({ deal, t }: { deal: Deal; t: Dictionary["deals"] }) {
  if (deal.status === "guide") return null;
  const live = deal.status === "in_force";
  return (
    <p className={`inline-flex items-center gap-2 rounded-full px-3 py-1 text-sm font-semibold ${live ? "bg-ok-bg text-ok" : "bg-warn-bg text-warn"}`} data-deal-status={deal.status}>
      <span aria-hidden="true" className={`size-2.5 shrink-0 rounded-full ${live ? "bg-ok" : "border-2 border-warn"}`} />
      {(live ? t.inForce : t.signed).replace("{date}", deal.since)}
    </p>
  );
}
