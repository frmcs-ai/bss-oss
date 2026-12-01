import { getTranslations } from "next-intl/server";
import { SliceGrid } from "@/components/noc/slice-grid";

export async function generateMetadata() {
  const t = await getTranslations("noc.slices");
  return { title: t("title") };
}

export default async function SlicesPage() {
  const t = await getTranslations("noc.slices");
  return (
    <div className="space-y-4">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm text-muted-foreground">{t("subtitle")}</p>
      </header>
      <SliceGrid />
    </div>
  );
}
