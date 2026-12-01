"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockProduct } from "@/lib/mock/catalog";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["catalog.products"],
    queryFn: async () => (await (await fetch("/api/catalog")).json()) as { products: MockProduct[] },
  });

  return (
    <div className="space-y-4">
      <PageHeader title="Products" subtitle="TMF620 Product Catalog Management — read-only listing." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-64" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Name</TableHead>
                  <TableHead>Family</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Price</TableHead>
                  <TableHead>Charging policy</TableHead>
                  <TableHead>Valid from</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.products ?? []).map((p) => (
                  <TableRow key={p.id}>
                    <TableCell className="font-mono text-xs">{p.id}</TableCell>
                    <TableCell className="font-medium">{p.name}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{p.family}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={p.status}
                        tone={p.status === "active" ? "ok" : p.status === "draft" ? "info" : "muted"}
                      />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {p.price.recurring.toFixed(2)} {p.price.currency} / {p.price.period}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{p.chargingPolicyId}</TableCell>
                    <TableCell>
                      <Timestamp value={p.validFrom} />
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
