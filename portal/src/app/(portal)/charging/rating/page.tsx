"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import type { MockChargingPolicy } from "@/lib/mock/catalog";
import { formatNumber } from "@/lib/utils";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["charging.policies"],
    queryFn: async () =>
      (await (await fetch("/api/charging?view=policies")).json()) as { policies: MockChargingPolicy[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader
        title="Rating policies"
        subtitle="Read-only viewer of active rating policies. The designer lives in Catalog Studio."
      />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-48" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Name</TableHead>
                  <TableHead>Mode</TableHead>
                  <TableHead>Grant</TableHead>
                  <TableHead>Validity</TableHead>
                  <TableHead>Rate</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.policies ?? []).map((p) => (
                  <TableRow key={p.id}>
                    <TableCell className="font-mono text-xs">{p.id}</TableCell>
                    <TableCell className="font-medium">{p.name}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={p.mode}
                        tone={p.mode === "online-prepaid" ? "warn" : p.mode === "hybrid" ? "info" : "muted"}
                      />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {p.grantSize > 0 ? `${formatNumber(p.grantSize)} ${p.grantUnitLabel}` : "—"}
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {p.validity > 0 ? `${p.validity}s` : "—"}
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {p.ratesPerUnit > 0 ? `${p.ratesPerUnit.toFixed(9)} ${p.ratesCurrency}` : "—"}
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
