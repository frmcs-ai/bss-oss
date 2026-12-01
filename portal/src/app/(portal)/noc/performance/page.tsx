import { getTranslations } from "next-intl/server";
import { GrafanaEmbed } from "@/components/noc/grafana-embed";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { publicEnv } from "@/lib/env";

export async function generateMetadata() {
  const t = await getTranslations("noc.performance");
  return { title: t("title") };
}

export default async function PerfPage() {
  const t = await getTranslations("noc.performance");
  return (
    <div className="space-y-4">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm text-muted-foreground">
          TS 28.554 KPIs via the Grafana dashboards shipped by deploy/helm/charts/exporters.
        </p>
      </header>

      <Tabs defaultValue="bss">
        <TabsList>
          <TabsTrigger value="bss">{t("dashboards.bss")}</TabsTrigger>
          <TabsTrigger value="slice">{t("dashboards.slice")}</TabsTrigger>
          <TabsTrigger value="mns">{t("dashboards.mns")}</TabsTrigger>
        </TabsList>
        <TabsContent value="bss">
          <GrafanaEmbed
            dashboardUid={publicEnv.dashboards.bss}
            title={t("dashboards.bss")}
            height={780}
          />
        </TabsContent>
        <TabsContent value="slice">
          <GrafanaEmbed
            dashboardUid={publicEnv.dashboards.slice}
            title={t("dashboards.slice")}
            height={780}
          />
        </TabsContent>
        <TabsContent value="mns">
          <GrafanaEmbed
            dashboardUid={publicEnv.dashboards.mns}
            title={t("dashboards.mns")}
            height={780}
          />
        </TabsContent>
      </Tabs>
    </div>
  );
}
