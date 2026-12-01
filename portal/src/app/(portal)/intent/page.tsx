"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockIntent, IntentLifecycle } from "@/lib/mock/intents";

const STATE_TONE: Record<IntentLifecycle, "ok" | "warn" | "crit" | "info" | "muted"> = {
  fulfilled: "ok",
  deployed: "info",
  received: "warn",
  compiled: "warn",
  degraded: "warn",
  conflict: "crit",
  retired: "muted",
};

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["intents"],
    queryFn: async () => (await (await fetch("/api/intent")).json()) as { intents: MockIntent[] },
  });

  const states: IntentLifecycle[] = ["received", "compiled", "deployed", "fulfilled", "conflict", "retired"];
  const intents = data?.intents ?? [];

  return (
    <div className="space-y-6">
      <PageHeader title="Intent Studio" subtitle="TMF921 intent lifecycle." />

      <section className="grid grid-cols-3 gap-3 md:grid-cols-6">
        {states.map((s) => (
          <Card key={s}>
            <CardContent className="space-y-1 p-3">
              <StatusPill status={s} tone={STATE_TONE[s]} />
              <div className="kpi-num text-2xl font-semibold tabular-nums">
                {intents.filter((i) => i.state === s).length}
              </div>
            </CardContent>
          </Card>
        ))}
      </section>

      <Card>
        <CardHeader>
          <CardTitle>Recent intents</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {isLoading ? (
            <Skeleton className="h-40" />
          ) : (
            intents.slice(0, 8).map((it) => (
              <Link
                key={it.id}
                href="/intent/designer"
                className="block rounded-md border p-3 transition-colors hover:bg-muted/40"
              >
                <div className="flex items-center justify-between gap-3">
                  <div>
                    <div className="font-medium">{it.name}</div>
                    <p className="mt-0.5 text-xs text-muted-foreground">{it.description}</p>
                  </div>
                  <div className="flex items-center gap-2">
                    <StatusPill status={it.state} tone={STATE_TONE[it.state]} />
                    <span className="text-xs text-muted-foreground">
                      <Timestamp value={it.updatedAt} />
                    </span>
                  </div>
                </div>
              </Link>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}
