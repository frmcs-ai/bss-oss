"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockAuditEntry } from "@/lib/mock/admin";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["admin.audit"],
    queryFn: async () =>
      (await (await fetch("/api/audit")).json()) as { live?: boolean; audit: MockAuditEntry[] },
    refetchInterval: 15_000,
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Audit log" subtitle="Every portal write emits one TMF688 event. This reads them back live from the event hub." />
      {data ? (
        <span
          className={
            "rounded px-2 py-1 text-xs " +
            (data.live ? "bg-severity-cleared/10 text-severity-cleared" : "bg-severity-major/10 text-severity-major")
          }
        >
          {data.live ? "live — TMF688 event hub" : "hub unreachable — demo data"}
        </span>
      ) : null}
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-64" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>When</TableHead>
                  <TableHead>Actor</TableHead>
                  <TableHead>Action</TableHead>
                  <TableHead>Target</TableHead>
                  <TableHead>Outcome</TableHead>
                  <TableHead>Detail</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.audit ?? []).map((a) => (
                  <TableRow key={a.id}>
                    <TableCell>
                      <Timestamp value={a.ts} />
                    </TableCell>
                    <TableCell className="font-mono text-xs">{a.actor}</TableCell>
                    <TableCell className="font-mono text-xs">{a.action}</TableCell>
                    <TableCell className="font-mono text-xs">{a.target}</TableCell>
                    <TableCell>
                      <StatusPill status={a.outcome} tone={a.outcome === "success" ? "ok" : "crit"} />
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">{a.detail ?? "—"}</TableCell>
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
