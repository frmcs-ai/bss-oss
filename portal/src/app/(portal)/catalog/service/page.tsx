"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import type { MockServiceSpec } from "@/lib/mock/catalog";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["catalog.services"],
    queryFn: async () => (await (await fetch("/api/catalog")).json()) as { services: MockServiceSpec[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Services" subtitle="TMF633 Service Catalog — network-facing specs." />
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
                  <TableHead>Category</TableHead>
                  <TableHead>Slice</TableHead>
                  <TableHead>DNN</TableHead>
                  <TableHead>QI</TableHead>
                  <TableHead>AMBR DL / UL</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.services ?? []).map((s) => (
                  <TableRow key={s.id}>
                    <TableCell className="font-mono text-xs">{s.id}</TableCell>
                    <TableCell className="font-medium">{s.name}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{s.category}</TableCell>
                    <TableCell className="font-mono text-xs">
                      {s.slice.sst} / {s.slice.sd}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{s.dnn}</TableCell>
                    <TableCell className="font-mono tabular-nums">{s.qi}</TableCell>
                    <TableCell className="font-mono text-xs">
                      {s.ambrDownlink} / {s.ambrUplink}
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
