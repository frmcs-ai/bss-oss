"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockBill } from "@/lib/mock/bills";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["bills.all"],
    queryFn: async () => (await (await fetch("/api/care/bills")).json()) as { bills: MockBill[] },
  });

  return (
    <div className="space-y-4">
      <PageHeader title="Billing" subtitle="TMF678 Customer Bill — read-only inquiry view." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-64" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Bill</TableHead>
                  <TableHead>Account</TableHead>
                  <TableHead>Cycle</TableHead>
                  <TableHead>Total</TableHead>
                  <TableHead>Paid</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Due</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.bills ?? []).map((b) => (
                  <TableRow key={b.id}>
                    <TableCell className="font-mono text-xs">{b.id}</TableCell>
                    <TableCell className="font-mono text-xs">{b.accountId}</TableCell>
                    <TableCell>
                      <Timestamp value={b.cycleStart} /> → <Timestamp value={b.cycleEnd} />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">{b.totalAmount.toFixed(2)} {b.currency}</TableCell>
                    <TableCell className="font-mono tabular-nums">{b.paidAmount.toFixed(2)} {b.currency}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={b.state}
                        tone={
                          b.state === "paid" ? "ok" : b.state === "overdue" ? "crit" : b.state === "due" ? "warn" : "muted"
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <Timestamp value={b.dueDate} />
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
