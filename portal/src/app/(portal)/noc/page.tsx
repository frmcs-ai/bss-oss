"use client";

// Client component: the KpiCards below receive `format` FUNCTION props, which
// cannot cross the RSC server→client boundary. The sibling charging page is a
// client component for the same reason. (Everything here — useTranslations,
// KpiCard, AlarmTable — is client-safe.)
import { useTranslations } from "next-intl";
import { KpiCard } from "@/components/noc/kpi-card";
import { AlarmTable } from "@/components/noc/alarm-table";
import { formatBitrate, formatDuration, formatNumber, formatPercent } from "@/lib/utils";

export default function NocOverview() {
  return <Inner />;
}

function Inner() {
  const t = useTranslations("noc.overview");
  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm text-muted-foreground">{t("headline")}</p>
      </header>

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <KpiCard
          title={t("kpis.criticalAlarms")}
          query="criticalAlarms"
          thresholds={{ warn: 1, crit: 5 }}
          format={(n) => (n === null ? "—" : formatNumber(n))}
        />
        <KpiCard
          title={t("kpis.majorAlarms")}
          query="majorAlarms"
          thresholds={{ warn: 5, crit: 20 }}
          format={(n) => (n === null ? "—" : formatNumber(n))}
        />
        <KpiCard
          title={t("kpis.onlineCcrP99")}
          query="onlineCcrP99"
          thresholds={{ warn: 0.05, crit: 0.1 }}
          format={(n) => (n === null ? "—" : formatDuration(n))}
          hint="Target < 100 ms"
        />
        <KpiCard
          title={t("kpis.onlineCcrSuccess")}
          query="onlineCcrSuccess"
          thresholds={{ warn: 0.995, crit: 0.99, invert: true }}
          format={(n) => (n === null ? "—" : formatPercent(n, 3))}
          hint="SLO 99.9%"
        />
        <KpiCard
          title={t("kpis.nfsUp")}
          query="nfsUp"
          format={(n) => (n === null ? "—" : formatNumber(n))}
        />
        <KpiCard
          title={t("kpis.registeredUe")}
          query="registeredUe"
          format={(n) => (n === null ? "—" : formatNumber(n))}
        />
        <KpiCard
          title={t("kpis.activeSessions")}
          query="activeSessions"
          format={(n) => (n === null ? "—" : formatNumber(n))}
        />
        <KpiCard
          title={t("kpis.upfThroughput")}
          query="upfThroughput"
          format={(n) => (n === null ? "—" : formatBitrate(n))}
        />
      </section>

      <section className="space-y-2">
        <h2 className="text-lg font-semibold">Live alarms</h2>
        <AlarmTable />
      </section>
    </div>
  );
}
