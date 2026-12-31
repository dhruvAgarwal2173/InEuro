// The plan page is one list of everything to get ready, in the order a business meets it.
// This file says which part of the list a step or a licence belongs to. Pure.
import type { Licence } from "./catalog";
import type { ExportPosition, PlanResponse } from "./planApi";

export const GROUPS = ["business", "product", "europe", "shipment", "refunds"] as const;
export type Group = (typeof GROUPS)[number];

/** Every step of data/seed/actions.yaml. A step added there and not here is shown under "business" (a test says so first). */
export const STEP_GROUP: Record<string, Group> = {
  "dgft-account": "business",
  "iec-apply": "business",
  "trade-connect": "business",
  "eu-deal-read": "europe",
  "origin-proof": "europe",
  "trade-fairs": "europe",
  "refund-rate": "refunds",
  "refund-garments": "refunds",
};
export const groupOfStep = (id: string): Group => STEP_GROUP[id] ?? "business";

// A plant health certificate is issued for one consignment at a time.
const EACH_SHIPMENT = ["phytosanitary"];
/** A licence the law or a scheme asks for is part of getting the product ready; one the buyer's country asks for, of getting ready for Europe. */
export const groupOfLicence = (id: string, need: Licence["need"]): Group => (EACH_SHIPMENT.includes(id) ? "shipment" : need === "buyer" ? "europe" : "product");

// ---- what the product part may say about a product, from its reconciled position ---------------------

/**
 * The products the page may say have no licence of their own to get: those no licence the law or
 * the buyer asks for covers, and about whose export nothing at all is known. A product with a
 * position is never here: the page says its position instead, in the same words as the box above.
 * Nothing at all when the answer names a licence this build cannot word (`known`), or is from an
 * API that does not send licences or positions (null): silence must never read as "nothing needed".
 */
export function plainProducts(products: string[], licences: PlanResponse["licences"], positions: PlanResponse["export"], known: (id: string) => boolean): string[] {
  if (!licences || !positions || !licences.every((l) => known(l.id))) return [];
  const covered = new Set(licences.filter((l) => l.need !== "benefits").flatMap((l) => l.hs6));
  const placed = new Set(positions.map((p) => p.hs6));
  return products.filter((hs6) => !covered.has(hs6) && !placed.has(hs6));
}

/** Decided from the reconciled status alone: a narrower fact that limits some kinds already makes it "varies".
 * Whether nothing known about these products stops or limits their export: the box is then told as information, not as a warning. */
export function calm(positions: ExportPosition[]): boolean {
  return positions.every((p) => p.pending.length === 0 && (p.status === "free" || p.status === ""));
}
