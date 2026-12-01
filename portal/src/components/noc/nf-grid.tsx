"use client";

import { useQuery } from "@tanstack/react-query";
import { Card, CardContent } from "@/components/ui/card";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

interface NfRow {
  nf: string;
  namespace: string;
  up: boolean;
  instances: number;
}

export function NfGrid() {
  const { data, isLoading, isError, error } = useQuery({
    queryKey: ["nfs"],
    queryFn: async () => {
      const res = await fetch("/api/nfs");
      return (await res.json()) as { nfs: NfRow[]; error?: string };
    },
    refetchInterval: 15_000,
  });

  if (isLoading) {
    return (
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
        {Array.from({ length: 8 }).map((_, i) => (
          <Skeleton key={i} className="h-24" />
        ))}
      </div>
    );
  }

  if (isError) return <ErrorBanner message={(error as Error).message} />;
  if (data?.error) return <ErrorBanner message={data.error} />;
  if (!data?.nfs?.length) return <EmptyState title="No NF telemetry" />;

  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
      {data.nfs.map((n) => (
        <Card
          key={`${n.namespace}/${n.nf}`}
          className={cn(
            "transition-colors",
            n.up
              ? "border-severity-cleared/40"
              : "border-severity-critical bg-severity-critical/10",
          )}
        >
          <CardContent className="space-y-1 p-4">
            <div className="flex items-center justify-between">
              <div className="font-mono text-xs uppercase tracking-wide text-muted-foreground">
                {n.namespace}
              </div>
              <span
                aria-label={n.up ? "up" : "down"}
                className={cn(
                  "size-2 rounded-full",
                  n.up ? "bg-severity-cleared" : "bg-severity-critical animate-pulse-severity",
                )}
              />
            </div>
            <div className="text-lg font-semibold">{n.nf.toUpperCase()}</div>
            <div className="text-xs text-muted-foreground">
              {n.instances} replica{n.instances === 1 ? "" : "s"}
            </div>
          </CardContent>
        </Card>
      ))}
    </div>
  );
}
