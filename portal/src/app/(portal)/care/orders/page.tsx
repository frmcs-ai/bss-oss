"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockOrder } from "@/lib/mock/orders";

const STATE_TONE = {
  acknowledged: "info",
  inProgress: "warn",
  pending: "warn",
  completed: "ok",
  failed: "crit",
  cancelled: "muted",
} as const;

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["orders.all"],
    queryFn: async () => (await (await fetch("/api/care/orders")).json()) as { orders: MockOrder[] },
  });

  return (
    <div className="space-y-4">
      <PageHeader title="Orders" subtitle="TMF622 Product Order — read-only view for care agents." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-64" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Description</TableHead>
                  <TableHead>Channel</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Account</TableHead>
                  <TableHead>Created</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.orders ?? []).map((o) => (
                  <TableRow key={o.id}>
                    <TableCell className="font-mono text-xs">{o.id}</TableCell>
                    <TableCell>{o.description}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{o.channel}</TableCell>
                    <TableCell>
                      <StatusPill status={o.state} tone={STATE_TONE[o.state] ?? "muted"} />
                    </TableCell>
                    <TableCell className="font-mono text-xs">{o.accountId}</TableCell>
                    <TableCell>
                      <Timestamp value={o.orderDate} />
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
