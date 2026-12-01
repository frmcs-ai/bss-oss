"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { Beaker, Brain, Cpu, GaugeCircle } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockModel } from "@/lib/mock/ai";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["ai.models"],
    queryFn: async () => (await (await fetch("/api/ai?view=models")).json()) as { models: MockModel[] },
  });

  const models = data?.models ?? [];
  const prod = models.filter((m) => m.stage === "production");
  const drifting = models.filter((m) => m.drift.status !== "ok");

  return (
    <div className="space-y-6">
      <PageHeader
        title="AI / ML Studio"
        subtitle="TMF915 + 3GPP TS 28.105 + IG1251 AI canvases."
      />

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <Tile icon={<Brain className="size-4" />} label="Models" value={models.length} href="/ai/models" loading={isLoading} />
        <Tile icon={<Cpu className="size-4" />} label="In production" value={prod.length} href="/ai/inference" loading={isLoading} />
        <Tile icon={<Beaker className="size-4" />} label="Training jobs" value="—" href="/ai/training" loading={isLoading} />
        <Tile icon={<GaugeCircle className="size-4" />} label="Drift / alert" value={drifting.length} href="/ai/drift" loading={isLoading} />
      </section>

      <Card>
        <CardHeader>
          <CardTitle>Production models</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {isLoading ? (
            <Skeleton className="h-40" />
          ) : (
            prod.map((m) => (
              <div key={m.id} className="rounded-md border p-3">
                <div className="flex items-center justify-between">
                  <div>
                    <div className="font-medium">{m.name}</div>
                    <div className="font-mono text-[11px] text-muted-foreground">
                      {m.id} · {m.version} · {m.framework}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <StatusPill
                      status={m.drift.status}
                      tone={m.drift.status === "ok" ? "ok" : m.drift.status === "warn" ? "warn" : "crit"}
                    />
                    <span className="text-xs text-muted-foreground">
                      eval <Timestamp value={m.lastEvaluatedAt} />
                    </span>
                  </div>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function Tile({
  icon,
  label,
  value,
  href,
  loading,
}: {
  icon: React.ReactNode;
  label: string;
  value: number | string;
  href: string;
  loading: boolean;
}) {
  return (
    <Link href={href}>
      <Card className="transition-colors hover:bg-muted/40">
        <CardContent className="space-y-1 p-4">
          <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
            {icon}
            {label}
          </div>
          {loading ? <Skeleton className="h-8 w-16" /> : <div className="kpi-num text-2xl font-semibold tabular-nums">{value}</div>}
        </CardContent>
      </Card>
    </Link>
  );
}
