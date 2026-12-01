"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockDriftRecord } from "@/lib/mock/provisioning";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["pv.drift"],
    queryFn: async () =>
      (await (await fetch("/api/provisioning")).json()) as { drift: MockDriftRecord[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader
        title="Drift"
        subtitle="TMF638 ↔ Nudr divergence detected by the reconciler. Auto-reconciled records show their resolution."
      />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-48" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>UE</TableHead>
                  <TableHead>Field</TableHead>
                  <TableHead>TMF638 value</TableHead>
                  <TableHead>Nudr value</TableHead>
                  <TableHead>Detected</TableHead>
                  <TableHead>Resolution</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.drift ?? []).map((d) => (
                  <TableRow key={d.id}>
                    <TableCell className="font-mono text-xs">{d.ueId}</TableCell>
                    <TableCell className="font-mono text-xs">{d.field}</TableCell>
                    <TableCell className="font-mono text-xs">{d.tmf638Value}</TableCell>
                    <TableCell className="font-mono text-xs">{d.nudrValue}</TableCell>
                    <TableCell>
                      <Timestamp value={d.detectedAt} />
                    </TableCell>
                    <TableCell>
                      <StatusPill
                        status={d.resolution}
                        tone={
                          d.resolution === "auto-reconciled"
                            ? "ok"
                            : d.resolution === "pending"
                              ? "warn"
                              : "muted"
                        }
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
