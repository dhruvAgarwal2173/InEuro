// The plan page is one list of everything to get ready, in the order a business meets it.
// This file says which part of the list a step or a licence belongs to. Pure.
import type { Licence } from "./catalog";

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
