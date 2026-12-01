"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockTrainingJob } from "@/lib/mock/ai";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["ai.training"],
    queryFn: async () => (await (await fetch("/api/ai?view=training")).json()) as { jobs: MockTrainingJob[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Training" subtitle="TS 28.105 training jobs across the registry." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-32" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Job</TableHead>
                  <TableHead>Model</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Started</TableHead>
                  <TableHead>Finished</TableHead>
                  <TableHead>Metrics</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.jobs ?? []).map((j) => (
                  <TableRow key={j.id}>
                    <TableCell className="font-mono text-xs">{j.id}</TableCell>
                    <TableCell className="font-mono text-xs">{j.modelId}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={j.state}
                        tone={j.state === "succeeded" ? "ok" : j.state === "failed" ? "crit" : j.state === "running" ? "info" : "warn"}
                      />
                    </TableCell>
                    <TableCell>
                      <Timestamp value={j.startedAt} />
                    </TableCell>
                    <TableCell>
                      <Timestamp value={j.finishedAt} />
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {j.metrics
                        ? Object.entries(j.metrics)
                            .map(([k, v]) => `${k}=${v}`)
                            .join(" · ")
                        : "—"}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
