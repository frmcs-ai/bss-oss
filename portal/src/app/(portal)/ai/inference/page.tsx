"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { formatNumber } from "@/lib/utils";
import type { MockInferenceEndpoint } from "@/lib/mock/ai";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["ai.inference"],
    queryFn: async () =>
      (await (await fetch("/api/ai?view=inference")).json()) as { endpoints: MockInferenceEndpoint[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Inference" subtitle="Live inference endpoints, QPS + p99 + CPU." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-32" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Endpoint</TableHead>
                  <TableHead>Model</TableHead>
                  <TableHead>URL</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>QPS</TableHead>
                  <TableHead>p99</TableHead>
                  <TableHead>CPU</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.endpoints ?? []).map((e) => (
                  <TableRow key={e.id}>
                    <TableCell className="font-mono text-xs">{e.id}</TableCell>
                    <TableCell className="font-mono text-xs">{e.modelId}</TableCell>
                    <TableCell className="font-mono text-xs">{e.url}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={e.state}
                        tone={e.state === "online" ? "ok" : e.state === "degraded" ? "warn" : "crit"}
                      />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">{formatNumber(e.qps)}</TableCell>
                    <TableCell className="font-mono tabular-nums">{e.p99ms} ms</TableCell>
                    <TableCell className="font-mono tabular-nums">{(e.cpu * 100).toFixed(0)}%</TableCell>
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
