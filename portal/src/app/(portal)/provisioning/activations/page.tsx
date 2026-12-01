"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, Clock, Loader2, Pencil, XCircle } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import { DefinitionList } from "@/components/common/definition-list";
import type { MockActivation } from "@/lib/mock/provisioning";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["pv.activations"],
    queryFn: async () =>
      (await (await fetch("/api/provisioning")).json()) as { activations: MockActivation[] },
  });

  return (
    <div className="space-y-4">
      <PageHeader
        title="Activations"
        subtitle="TMF664 north → Nudr/Nudm south. Each card shows the Nudr write sequence as it lands."
      />
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {isLoading ? (
          <Skeleton className="h-80" />
        ) : (
          (data?.activations ?? []).map((a) => (
            <Card key={a.id}>
              <CardHeader className="pb-2">
                <CardTitle className="flex items-center justify-between gap-2">
                  <span className="font-mono text-sm">{a.id}</span>
                  <div className="flex items-center gap-2">
                    {a.live && (a.kind === "subscriber" || a.kind === "policy") ? (
                      <Link href={`/provisioning/${a.kind === "policy" ? "policy" : "new"}?edit=${a.id}`}>
                        <Button variant="outline" size="sm">
                          <Pencil className="size-3.5" /> Edit
                        </Button>
                      </Link>
                    ) : null}
                    <StatusPill
                      status={a.state}
                      tone={
                        a.state === "completed"
                          ? "ok"
                          : a.state === "failed"
                            ? "crit"
                            : a.state === "writing"
                              ? "info"
                              : "warn"
                      }
                    />
                  </div>
                </CardTitle>
              </CardHeader>
              <CardContent>
                <DefinitionList
                  cols={2}
                  items={[
                    { label: "UE", value: a.ueId, mono: true },
                    { label: "Order", value: a.orderId, mono: true },
                    { label: "Started", value: <Timestamp value={a.startedAt} /> },
                    { label: "Finished", value: <Timestamp value={a.finishedAt} /> },
                  ]}
                />
                <ol className="mt-3 space-y-1 text-xs">
                  {a.nudrSteps.map((s, i) => (
                    <li key={i} className="flex items-center gap-2 rounded border px-2 py-1">
                      <StepIcon outcome={s.outcome} />
                      <span className="flex-1 font-mono">{s.step}</span>
                      {s.ts ? (
                        <span className="text-muted-foreground">
                          <Timestamp value={s.ts} />
                        </span>
                      ) : null}
                    </li>
                  ))}
                </ol>
                {a.errorCode ? (
                  <div className="mt-2 rounded bg-severity-critical/10 px-2 py-1 font-mono text-xs text-severity-critical">
                    error {a.errorCode}
                  </div>
                ) : null}
              </CardContent>
            </Card>
          ))
        )}
      </div>
    </div>
  );
}

function StepIcon({ outcome }: { outcome: "ok" | "fail" | "pending" }) {
  if (outcome === "ok") return <CheckCircle2 className="size-3.5 text-severity-cleared" />;
  if (outcome === "fail") return <XCircle className="size-3.5 text-severity-critical" />;
  if (outcome === "pending") return <Loader2 className="size-3.5 animate-spin text-severity-info" />;
  return <Clock className="size-3.5 text-muted-foreground" />;
}
