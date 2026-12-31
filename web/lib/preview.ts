import type { Metadata } from "next";
import type { Dictionary } from "@/dictionaries/en";
import { ORIGIN, base } from "./paths";

// What a chat app or a social site shows when a link to the site is sent: the name, the tagline and one picture
// (public/og.png, 1200 x 630). The pages are static files, so the preview is the same for every address,
// a plan's link included: it cannot say whose plan it is or how far it has got.
// These readers need whole addresses. Next.js does not add the base path to them, so base() does.
export function preview(t: Pick<Dictionary, "appName" | "home">, path?: string): Pick<Metadata, "metadataBase" | "openGraph" | "twitter"> {
  const title = t.appName;
  const description = t.home.headline;
  const image = { url: base("/og.png"), width: 1200, height: 630, alt: `${t.appName}. ${description}` };
  return {
    metadataBase: new URL(ORIGIN),
    openGraph: { siteName: t.appName, type: "website", title, description, images: [image], ...(path ? { url: base(path) } : {}) },
    twitter: { card: "summary_large_image", title, description, images: [image] },
  };
}
