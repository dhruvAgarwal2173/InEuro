import type { Metadata } from "next";
import { defaultLang, getDictionary, languages } from "@/lib/i18n";

const target = `/${defaultLang}/`;
const t = getDictionary(defaultLang);

export const metadata: Metadata = { title: t.appName, robots: { index: false }, alternates: { canonical: target } };

// Static hosting has no server redirect, so this page forwards the visitor.
export default function Root() {
  return (
    <main className="mx-auto max-w-xl px-5 py-16">
      {/* Goes to the language chosen earlier on this device, if any; otherwise the refresh below takes over. */}
      <script
        dangerouslySetInnerHTML={{
          __html: `try{var l=localStorage.getItem("lang");if(${JSON.stringify(languages)}.indexOf(l)>=0)location.replace("/"+l+"/")}catch(e){}`,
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
