import { getTranslations } from "next-intl/server";
import { NfGrid } from "@/components/noc/nf-grid";

export async function generateMetadata() {
  const t = await getTranslations("noc.topology");
  return { title: t("title") };
}

export default async function TopologyPage() {
  const t = await getTranslations("noc.topology");
  return (
    <div className="space-y-4">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm text-muted-foreground">{t("subtitle")}</p>
      </header>
      <NfGrid />
    </div>
  );
}
