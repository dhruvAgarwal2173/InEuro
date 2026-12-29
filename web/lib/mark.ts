import { storedJs } from "./paths";

/**
 * Runs before the first paint of a page load (inline, in the layout): marks <html> when a plan is saved on
 * this device. The stylesheet shows the plan bar and the home page's "Your plan" banner from that mark, so
 * neither pops in after the script has started and pushes the page down (docs/FLOW.md 2.13).
 * The test is `hasSubject` (lib/flow.ts) written out by hand. PlanBar keeps the mark right from then on.
 */
export const MARK_SAVED_PLAN = `try{var p=JSON.parse(${storedJs("profile")}||"null");if(p&&p.v===2&&(p.stage==="no_business"||(p.stage&&p.products&&p.products.length)))document.documentElement.setAttribute("data-plan","")}catch(e){}`;
