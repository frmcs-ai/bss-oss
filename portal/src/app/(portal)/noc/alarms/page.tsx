import { getTranslations } from "next-intl/server";
import { AlarmTable } from "@/components/noc/alarm-table";

export async function generateMetadata() {
  const t = await getTranslations("noc.alarms");
  return { title: t("title") };
}

export default async function AlarmsPage() {
  const t = await getTranslations("noc.alarms");
  return (
    <div className="space-y-4">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
      </header>
      <AlarmTable />
    </div>
  );
}
