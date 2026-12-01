"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockModel } from "@/lib/mock/ai";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["ai.drift"],
    queryFn: async () => (await (await fetch("/api/ai?view=models")).json()) as { models: MockModel[] },
  });
  const sorted = [...(data?.models ?? [])].sort((a, b) => b.drift.psi - a.drift.psi);
  return (
    <div className="space-y-4">
      <PageHeader title="Drift" subtitle="Population Stability Index per model; sorted worst first." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-48" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Model</TableHead>
                  <TableHead>Family</TableHead>
                  <TableHead>Stage</TableHead>
                  <TableHead>PSI</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Last evaluated</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {sorted.map((m) => (
                  <TableRow key={m.id}>
                    <TableCell className="font-medium">{m.name}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{m.family}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{m.stage}</TableCell>
                    <TableCell className="font-mono tabular-nums">{m.drift.psi.toFixed(2)}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={m.drift.status}
                        tone={m.drift.status === "ok" ? "ok" : m.drift.status === "warn" ? "warn" : "crit"}
                      />
                    </TableCell>
                    <TableCell>
                      <Timestamp value={m.lastEvaluatedAt} />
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
