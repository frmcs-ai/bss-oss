"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import type { MockResourceSpec } from "@/lib/mock/catalog";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["catalog.resources"],
    queryFn: async () => (await (await fetch("/api/catalog")).json()) as { resources: MockResourceSpec[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Resources" subtitle="TMF634 Resource Catalog — physical and virtual resources." />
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
                  <TableHead>Category</TableHead>
                  <TableHead>Vendor</TableHead>
                  <TableHead>Status</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.resources ?? []).map((r) => (
                  <TableRow key={r.id}>
                    <TableCell className="font-mono text-xs">{r.id}</TableCell>
                    <TableCell className="font-medium">{r.name}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{r.category}</TableCell>
                    <TableCell>{r.vendor}</TableCell>
                    <TableCell>
                      <StatusPill status={r.status} tone={r.status === "active" ? "ok" : "muted"} />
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
