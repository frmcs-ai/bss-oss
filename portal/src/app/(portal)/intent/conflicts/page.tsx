"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/common/empty-state";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockIntent } from "@/lib/mock/intents";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["intents.conflicts"],
    queryFn: async () => (await (await fetch("/api/intent")).json()) as { intents: MockIntent[] },
  });
  const conflicts = (data?.intents ?? []).filter((i) => i.conflictsWith?.length);
  return (
    <div className="space-y-4">
      <PageHeader title="Conflicts" subtitle="Intents that contradict each other and need operator review." />
      {isLoading ? (
        <Skeleton className="h-32" />
      ) : conflicts.length === 0 ? (
        <EmptyState title="No active conflicts" />
      ) : (
        <div className="space-y-3">
          {conflicts.map((c) => (
            <Card key={c.id}>
              <CardContent className="space-y-2 p-4">
                <div className="flex items-center justify-between">
                  <div>
                    <div className="font-medium">{c.name}</div>
                    <div className="text-xs text-muted-foreground">{c.description}</div>
                  </div>
                  <StatusPill status="conflict" tone="crit" />
                </div>
                <div className="rounded border bg-card/30 p-2 font-mono text-xs">{c.expression}</div>
                <div className="text-xs text-muted-foreground">
                  Conflicts with:{" "}
                  {c.conflictsWith?.map((id) => (
                    <span key={id} className="ms-1 font-mono">
                      {id}
                    </span>
                  ))}{" "}
                  · detected <Timestamp value={c.updatedAt} />
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      )}
    </div>
  );
}
