"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockUser } from "@/lib/mock/admin";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["admin.users"],
    queryFn: async () => (await (await fetch("/api/admin?view=users")).json()) as { users: MockUser[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Users" subtitle="TMF672 User Roles & Permissions — read-only listing." />
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-48" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead>Email</TableHead>
                  <TableHead>Roles</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Last sign-in</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.users ?? []).map((u) => (
                  <TableRow key={u.id}>
                    <TableCell className="font-medium">{u.name}</TableCell>
                    <TableCell className="font-mono text-xs">{u.email}</TableCell>
                    <TableCell>
                      <div className="flex flex-wrap gap-1">
                        {u.roles.map((r) => (
                          <span key={r} className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px]">
                            {r}
                          </span>
                        ))}
                      </div>
                    </TableCell>
                    <TableCell>
                      <StatusPill status={u.status} tone={u.status === "active" ? "ok" : "muted"} />
                    </TableCell>
                    <TableCell>
                      <Timestamp value={u.lastSignIn} />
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
