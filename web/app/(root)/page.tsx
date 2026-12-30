import type { Metadata } from "next";
import { defaultLang, getDictionary, languages } from "@/lib/i18n";
import { base, storedJs } from "@/lib/paths";
import { preview } from "@/lib/preview";

// Written by hand into the page, so the base path is added here: Next.js adds it only to its own links.
const target = base(`/${defaultLang}/`);
const t = getDictionary(defaultLang);

// The address people pass on most is this one, and the apps that draw a link's preview do not follow the forward below.
export const metadata: Metadata = { title: t.appName, description: t.home.headline, robots: { index: false }, alternates: { canonical: target }, ...preview(t, "/") };

// Static hosting has no server redirect, so this page forwards the visitor.
export default function Root() {
  return (
    <main className="mx-auto max-w-xl px-5 py-16">
      {/* Goes to the language chosen earlier on this device, if any; otherwise the refresh below takes over. */}
      <script
        dangerouslySetInnerHTML={{
          __html: `try{var l=${storedJs("lang")};if(${JSON.stringify(languages)}.indexOf(l)>=0)location.replace(${JSON.stringify(base("/"))}+l+"/")}catch(e){}`,
        }}
      />
      <meta httpEquiv="refresh" content={`0; url=${target}`} />
      <h1 className="text-2xl font-bold">{t.redirect.title}</h1>
      <p className="mt-4">
        <a className="inline-flex min-h-12 items-center font-semibold text-accent underline" href={target}>
          {t.redirect.link}
        </a>
      </p>
    </main>
  );
}
