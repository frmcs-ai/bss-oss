"use client";

import { useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Badge } from "@/components/ui/badge";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";

interface ServiceTest {
  id: string;
  name?: string;
  state?: string;
  startDateTime?: string;
  endDateTime?: string;
  service?: { id?: string; name?: string };
}

export default function TestsPage() {
  const t = useTranslations("noc.tests");
  const tc = useTranslations("common");
  const { data, isLoading, isError, error } = useQuery({
    queryKey: ["service-tests"],
    queryFn: async () => {
      const res = await fetch("/api/service-tests");
      return (await res.json()) as { tests: ServiceTest[]; error?: string; note?: string };
    },
    refetchInterval: 30_000,
  });

  return (
    <div className="space-y-4">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm text-muted-foreground">TMF653 Service Test Management</p>
      </header>

      <Card>
        <CardHeader>
          <CardTitle>Recent runs</CardTitle>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <Skeleton className="h-40" />
          ) : isError ? (
            <ErrorBanner message={(error as Error).message} />
          ) : data?.error ? (
            <ErrorBanner message={data.error} />
          ) : data?.note ? (
            <EmptyState title={data.note} hint={tc("needsBackend")} />
          ) : !data?.tests?.length ? (
            <EmptyState title={tc("empty")} />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Test</TableHead>
                  <TableHead>Service</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Started</TableHead>
                  <TableHead>Ended</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.tests.map((row) => (
                  <TableRow key={row.id}>
                    <TableCell className="font-medium">{row.name ?? row.id}</TableCell>
                    <TableCell className="text-muted-foreground">
                      {row.service?.name ?? row.service?.id ?? "—"}
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">{row.state ?? "—"}</Badge>
                    </TableCell>
                    <TableCell>
                      <Timestamp value={row.startDateTime} />
                    </TableCell>
                    <TableCell>
                      <Timestamp value={row.endDateTime} />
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
