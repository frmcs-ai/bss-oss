"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { formatNumber } from "@/lib/utils";
import type { MockTenant } from "@/lib/mock/admin";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["admin.tenants"],
    queryFn: async () => (await (await fetch("/api/admin?view=tenants")).json()) as { tenants: MockTenant[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Tenants" subtitle="Operator + MVNO + B2B sub-tenants. ODA-aligned." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-32" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Tenant</TableHead>
                  <TableHead>Kind</TableHead>
                  <TableHead>Subscribers</TableHead>
                  <TableHead>Status</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.tenants ?? []).map((t) => (
                  <TableRow key={t.id}>
                    <TableCell className="font-medium">{t.name}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{t.kind}</TableCell>
                    <TableCell className="font-mono tabular-nums">{formatNumber(t.subscribers)}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={t.status}
                        tone={t.status === "active" ? "ok" : t.status === "onboarding" ? "info" : "warn"}
                      />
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
