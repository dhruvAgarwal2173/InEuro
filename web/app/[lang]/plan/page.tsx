import type { Metadata } from "next";
import PlanView from "@/components/PlanView";
import { getActions, getLicences, getDealTariff, getDeals, getSchemes } from "@/lib/catalog";
import { getDictionary } from "@/lib/i18n";
import { preview } from "@/lib/preview";

export async function generateMetadata({ params }: { params: Promise<{ lang: string }> }): Promise<Metadata> {
  const { lang } = await params;
  const t = getDictionary(lang);
  return { title: t.plan.title, ...preview(t, `/${lang}/plan/`) };
}

// The plan is drawn in the browser, from the saved answers or the address. This page hands it the
// catalogue text it joins to the server's ids: the steps, the scheme names and the source credit.
export default async function Plan({ params }: { params: Promise<{ lang: string }> }) {
  const { lang } = await params;
  const dict = getDictionary(lang);
  const trade = getDealTariff("eu")?.trade;
  const deal = getDeals(lang).find((d) => d.slug === "eu");
  return (
    <PlanView
      lang={lang}
      locale={dict.locale}
      iec={dict.iec}
      form={dict.form}
      needs={dict.needs}
      relay={dict.relay}
      licences={getLicences(lang).map(({ id, need, name, body, text, link, check, relay, checked, when }) => ({ id, need, name, body, text, link, check, relay, checked, when }))}
      t={{
        plan: dict.plan,
        states: dict.intake.states,
        status: dict.status,
        appliesIf: dict.home.search.appliesIf,
        call: dict.schemes.call,
        email: dict.schemes.email,
        signed: dict.deals.signed,
        inForce: dict.deals.inForce,
        money: { million: dict.gains.million, billion: dict.gains.billion, under: dict.gains.under },
      }}
      actions={getActions(lang).map((a) => ({ id: a.id, title: a.title, text: a.text, link: a.link }))}
      schemes={getSchemes(lang).map((s) => ({ slug: s.slug, name: s.name, summary: s.summary, needs: s.needs }))}
      credit={trade ? { text: trade.credit, name: trade.name, page: trade.page } : null}
      deals={getDeals(lang)
        .filter((d) => d.status !== "guide")
        .map((d) => ({ slug: d.slug, title: d.title, status: d.status, since: d.since, checked: d.checked }))}
      deal={deal ? { status: deal.status, since: deal.since, checked: deal.checked } : null}
    />
  );
}
