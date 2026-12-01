"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowRight } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";
import type { MockIntent } from "@/lib/mock/intents";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["intents.trace"],
    queryFn: async () => (await (await fetch("/api/intent")).json()) as { intents: MockIntent[] },
  });
  const deployed = (data?.intents ?? []).filter(
    (i) => i.state === "fulfilled" || i.state === "deployed",
  );
  return (
    <div className="space-y-4">
      <PageHeader
        title="Translation trace"
        subtitle="From declared intent through compile → deploy → fulfil. Hover any step for spec refs."
      />
      {isLoading ? (
        <Skeleton className="h-48" />
      ) : (
        deployed.map((it) => (
          <Card key={it.id}>
            <CardHeader className="pb-2">
              <CardTitle className="flex items-center justify-between">
                <span>{it.name}</span>
                <span className="text-xs text-muted-foreground">
                  <Timestamp value={it.updatedAt} />
                </span>
              </CardTitle>
            </CardHeader>
            <CardContent>
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <Step label="Declared" sub={it.owner} />
                <ArrowRight className="size-3 text-muted-foreground" />
                <Step label="Compiled" sub="TMF921 normaliser" />
                <ArrowRight className="size-3 text-muted-foreground" />
                <Step label="Deployed" sub={it.targetSlice ? `slice ${it.targetSlice.sst}/${it.targetSlice.sd}` : "policy plane"} />
                <ArrowRight className="size-3 text-muted-foreground" />
                <Step label={it.state === "fulfilled" ? "Fulfilled" : "Monitoring"} sub="closed-loop runtime" />
              </div>
              <pre className="mt-3 overflow-x-auto rounded border bg-card/40 p-2 font-mono text-[11px]">
                {it.expression}
              </pre>
            </CardContent>
          </Card>
        ))
      )}
    </div>
  );
}

function Step({ label, sub }: { label: string; sub: string }) {
  return (
    <div className="rounded-md border bg-card px-2 py-1">
      <div className="font-medium">{label}</div>
      <div className="text-[10px] font-mono uppercase text-muted-foreground">{sub}</div>
    </div>
  );
}
