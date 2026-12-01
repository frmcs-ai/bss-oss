"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

interface PromResult {
  metric: Record<string, string>;
  value: [number, string];
}

type Threshold = { warn: number; crit: number; invert?: boolean };

interface Props {
  title: string;
  query: string; // BFF query name (whitelisted)
  format?: (n: number | null) => string;
  thresholds?: Threshold;
  hint?: string;
  /** Override the default 15s refresh. */
  refetchMs?: number;
}

export function KpiCard({ title, query, format, thresholds, hint, refetchMs = 15_000 }: Props) {
  const { data, isLoading, isError } = useQuery({
    queryKey: ["kpi", query],
    queryFn: async () => {
      const res = await fetch(`/api/prometheus/query?q=${encodeURIComponent(query)}`);
      const json = (await res.json()) as { result?: PromResult[]; error?: string };
      const v = json.result?.[0]?.value?.[1];
      const num = v === undefined ? null : Number(v);
      return Number.isFinite(num) ? num : null;
    },
    refetchInterval: refetchMs,
    staleTime: refetchMs / 2,
  });

  const display = isLoading
    ? null
    : format
      ? format(data ?? null)
      : data === null || data === undefined
        ? "—"
        : new Intl.NumberFormat().format(data);

  const tone =
    thresholds && typeof data === "number"
      ? severityFor(data, thresholds)
      : isError
        ? "warn"
        : "ok";

  return (
    <Card className={cn("relative overflow-hidden", toneRing(tone))}>
      <CardHeader className="pb-2">
        <CardTitle className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          {title}
        </CardTitle>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <Skeleton className="h-8 w-24" />
        ) : (
          <div className="kpi-num text-3xl font-semibold tabular-nums">{display}</div>
        )}
        {hint ? <p className="mt-1 text-xs text-muted-foreground">{hint}</p> : null}
      </CardContent>
      <span aria-hidden className={cn("absolute inset-x-0 bottom-0 h-1", toneStripe(tone))} />
    </Card>
  );
}

function severityFor(n: number, t: Threshold): "ok" | "warn" | "crit" {
  if (t.invert) {
    if (n <= t.crit) return "crit";
    if (n <= t.warn) return "warn";
    return "ok";
  }
  if (n >= t.crit) return "crit";
  if (n >= t.warn) return "warn";
  return "ok";
}

function toneRing(tone: "ok" | "warn" | "crit") {
  return tone === "crit"
    ? "ring-1 ring-severity-critical/60"
    : tone === "warn"
      ? "ring-1 ring-severity-minor/60"
      : undefined;
}

function toneStripe(tone: "ok" | "warn" | "crit") {
  return tone === "crit"
    ? "bg-severity-critical"
    : tone === "warn"
      ? "bg-severity-minor"
      : "bg-severity-cleared/70";
}
