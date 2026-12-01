"use client";

import { useQuery } from "@tanstack/react-query";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Skeleton } from "@/components/ui/skeleton";
import { formatBitrate, formatNumber } from "@/lib/utils";

interface SliceRow {
  sst: string;
  sd: string;
  registeredUe: number;
  activeSessions: number;
  upfBps: number;
}

export function SliceGrid() {
  const { data, isLoading, isError, error } = useQuery({
    queryKey: ["slices"],
    queryFn: async () => {
      const res = await fetch("/api/slices");
      return (await res.json()) as { slices: SliceRow[]; error?: string };
    },
    refetchInterval: 30_000,
  });

  if (isLoading) {
    return (
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        {Array.from({ length: 3 }).map((_, i) => (
          <Skeleton key={i} className="h-32" />
        ))}
      </div>
    );
  }

  if (isError) return <ErrorBanner message={(error as Error).message} />;
  if (data?.error) return <ErrorBanner message={data.error} />;
  if (!data?.slices?.length) return <EmptyState title="No slice telemetry" />;

  return (
    <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
      {data.slices.map((s) => (
        <Card key={`${s.sst}-${s.sd}`}>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center justify-between font-mono">
              <span>SST {s.sst}</span>
              <span className="text-xs text-muted-foreground">SD {s.sd}</span>
            </CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-3 gap-3 text-sm">
            <Metric label="UEs" value={formatNumber(s.registeredUe)} />
            <Metric label="Sessions" value={formatNumber(s.activeSessions)} />
            <Metric label="UPF" value={formatBitrate(s.upfBps)} />
          </CardContent>
        </Card>
      ))}
    </div>
  );
}

function Metric({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="text-xs uppercase tracking-wide text-muted-foreground">{label}</div>
      <div className="kpi-num text-lg font-semibold tabular-nums">{value}</div>
    </div>
  );
}
