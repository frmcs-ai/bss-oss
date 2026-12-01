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
    queryKey: ["catalog.charging"],
    queryFn: async () =>
      (await (await fetch("/api/catalog")).json()) as { charging: MockChargingPolicy[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader
        title="Charging policies"
        subtitle="Rating policies consumed by charging-mediation at grant time. 3GPP TS 32.290 / TS 32.291."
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
                  <TableHead>Grant size</TableHead>
                  <TableHead>Validity</TableHead>
                  <TableHead>Rate / unit</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.charging ?? []).map((c) => (
                  <TableRow key={c.id}>
                    <TableCell className="font-mono text-xs">{c.id}</TableCell>
                    <TableCell className="font-medium">{c.name}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={c.mode}
                        tone={c.mode === "online-prepaid" ? "warn" : c.mode === "hybrid" ? "info" : "muted"}
                      />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {c.grantSize > 0 ? `${formatNumber(c.grantSize)} ${c.grantUnitLabel}` : "—"}
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {c.validity > 0 ? `${c.validity} s` : "—"}
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {c.ratesPerUnit > 0
                        ? `${c.ratesPerUnit.toFixed(9)} ${c.ratesCurrency}`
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
