"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";
import { formatNumber } from "@/lib/utils";
import type { MockBalance } from "@/lib/mock/charging";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["charging.balances"],
    queryFn: async () =>
      (await (await fetch("/api/charging?view=balances")).json()) as { balances: MockBalance[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Balances" subtitle="TMF654 Prepay Balance — read-only listing." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-48" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Account</TableHead>
                  <TableHead>Subscriber</TableHead>
                  <TableHead>Bucket</TableHead>
                  <TableHead>Units</TableHead>
                  <TableHead>Policy</TableHead>
                  <TableHead>Valid until</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.balances ?? []).map((b) => (
                  <TableRow key={b.id}>
                    <TableCell className="font-mono text-xs">{b.id}</TableCell>
                    <TableCell className="font-mono text-xs">{b.accountId}</TableCell>
                    <TableCell className="font-mono text-xs">{b.subscriberId ?? "—"}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{b.bucket}</TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {formatNumber(b.units)} {b.unitLabel} {b.currency ?? ""}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{b.policyId}</TableCell>
                    <TableCell>
                      <Timestamp value={b.validityEnd} />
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
