"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import { EmptyState } from "@/components/common/empty-state";
import type { MockTicket } from "@/lib/mock/tickets";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["tickets.all"],
    queryFn: async () => (await (await fetch("/api/care/tickets")).json()) as { tickets: MockTicket[] },
  });

  return (
    <div className="space-y-4">
      <PageHeader title="Tickets" subtitle="TMF725 Trouble Ticket workspace." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-64" />
          ) : !data?.tickets?.length ? (
            <EmptyState title="No tickets" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Ref</TableHead>
                  <TableHead>Title</TableHead>
                  <TableHead>Category</TableHead>
                  <TableHead>Severity</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Assignee</TableHead>
                  <TableHead>Updated</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.tickets.map((t) => (
                  <TableRow key={t.id}>
                    <TableCell className="font-mono text-xs">{t.ref}</TableCell>
                    <TableCell>{t.title}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{t.category}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={t.severity}
                        tone={t.severity === "critical" ? "crit" : t.severity === "major" ? "warn" : "info"}
                      />
                    </TableCell>
                    <TableCell className="font-mono text-xs uppercase">{t.state}</TableCell>
                    <TableCell className="text-muted-foreground">{t.assignee ?? "—"}</TableCell>
                    <TableCell>
                      <Timestamp value={t.updatedAt} />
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
