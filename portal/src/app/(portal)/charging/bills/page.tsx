"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import type { MockBillCycle } from "@/lib/mock/charging";
import { formatNumber } from "@/lib/utils";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["charging.cycles"],
    queryFn: async () =>
      (await (await fetch("/api/charging?view=cycles")).json()) as { cycles: MockBillCycle[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Bill cycles" subtitle="Status of recent postpaid bill runs (TMF678)." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-32" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Cycle</TableHead>
                  <TableHead>Start</TableHead>
                  <TableHead>End</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Billed</TableHead>
                  <TableHead>Pending</TableHead>
                  <TableHead>Failed</TableHead>
                  <TableHead>Total</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.cycles ?? []).map((c) => (
                  <TableRow key={c.id}>
                    <TableCell className="font-mono text-xs">{c.id}</TableCell>
                    <TableCell>{c.cycleStart}</TableCell>
                    <TableCell>{c.cycleEnd}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={c.state}
                        tone={c.state === "closed" ? "ok" : c.state === "billing" || c.state === "rating" ? "info" : "warn"}
                      />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">{formatNumber(c.accountsBilled)}</TableCell>
                    <TableCell className="font-mono tabular-nums">{c.accountsPending}</TableCell>
                    <TableCell className="font-mono tabular-nums">{c.accountsFailed}</TableCell>
                    <TableCell className="font-mono tabular-nums">{formatNumber(c.total)}</TableCell>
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
