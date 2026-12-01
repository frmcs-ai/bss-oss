"use client";

import { useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";
import { SeverityBadge, type Severity } from "@/components/common/severity-badge";

interface ServiceProblem {
  id: string;
  description?: string;
  state?: string;
  priority?: string;
  occurDate?: string;
  ackTime?: string;
  resolutionDate?: string;
  reasonForProblem?: string;
  category?: string;
  service?: { id?: string; name?: string };
}

export default function ProblemsPage() {
  const t = useTranslations("noc.problems");
  const tc = useTranslations("common");
  const { data, isLoading, isError, error } = useQuery({
    queryKey: ["service-problems"],
    queryFn: async () => {
      const res = await fetch("/api/service-problems");
      return (await res.json()) as { problems: ServiceProblem[]; error?: string; note?: string };
    },
    refetchInterval: 30_000,
  });

  return (
    <div className="space-y-4">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm text-muted-foreground">TMF656 Service Problem Management</p>
      </header>

      <Card>
        <CardHeader>
          <CardTitle>Open service problems</CardTitle>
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
          ) : !data?.problems?.length ? (
            <EmptyState title={tc("empty")} />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Priority</TableHead>
                  <TableHead>Service</TableHead>
                  <TableHead>Reason</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Occurred</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.problems.map((row) => (
                  <TableRow key={row.id}>
                    <TableCell>
                      <SeverityBadge severity={priorityToSeverity(row.priority)} />
                    </TableCell>
                    <TableCell className="text-muted-foreground">
                      {row.service?.name ?? row.service?.id ?? "—"}
                    </TableCell>
                    <TableCell>{row.reasonForProblem ?? row.description ?? "—"}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{row.state ?? "—"}</TableCell>
                    <TableCell>
                      <Timestamp value={row.occurDate} />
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

function priorityToSeverity(p?: string): Severity {
  switch ((p ?? "").toLowerCase()) {
    case "1":
    case "critical":
      return "critical";
    case "2":
    case "major":
    case "high":
      return "major";
    case "3":
    case "minor":
    case "medium":
      return "minor";
    case "4":
    case "warning":
    case "low":
      return "warning";
    default:
      return "info";
  }
}
