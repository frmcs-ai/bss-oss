"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { Activity, AlertTriangle, Boxes, GitFork, Sparkles, Timer } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatNumber } from "@/lib/utils";
import type { Analysis, ServiceMap, Span, Trace, TraceSummary } from "@/lib/obs/client";

interface TracesData {
  traces: TraceSummary[];
  error?: string;
}

// Stable-ish colour per service for the waterfall bars.
const PALETTE = ["#6366f1", "#0ea5e9", "#10b981", "#f59e0b", "#ec4899", "#8b5cf6", "#14b8a6", "#ef4444"];
function serviceColor(svc: string): string {
  let h = 0;
  for (let i = 0; i < svc.length; i++) h = (h * 31 + svc.charCodeAt(i)) >>> 0;
  return PALETTE[h % PALETTE.length] ?? "#6366f1";
}

export default function Page() {
  const traces = useQuery({
    queryKey: ["obs.traces"],
    queryFn: async () => (await (await fetch("/api/observability/traces")).json()) as TracesData,
    refetchInterval: 5_000,
  });
  const services = useQuery({
    queryKey: ["obs.services"],
    queryFn: async () => (await (await fetch("/api/observability/services")).json()) as ServiceMap,
    refetchInterval: 8_000,
  });

  const list = traces.data?.traces ?? [];
  const errorTraces = list.filter((t) => t.hasError).length;
  const p95 = list.length ? percentile(list.map((t) => t.durationMs), 95) : 0;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Observability"
        subtitle="OpenTelemetry distributed traces across the BSS/OSS estate, with an AI root-cause copilot."
      />

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <Tile icon={<Activity className="size-4" />} label="Traces" value={list.length} loading={traces.isLoading} />
        <Tile icon={<Boxes className="size-4" />} label="Services" value={services.data?.services.length ?? 0} loading={services.isLoading} />
        <Tile icon={<AlertTriangle className="size-4" />} label="Error traces" value={errorTraces} loading={traces.isLoading} />
        <Tile icon={<Timer className="size-4" />} label="p95 latency" value={`${round1(p95)} ms`} loading={traces.isLoading} />
      </section>

      {traces.data?.error ? <ErrorBanner message="Trace backend unavailable" hint={traces.data.error} /> : null}

      <Tabs defaultValue="traces">
        <TabsList>
          <TabsTrigger value="traces">Traces</TabsTrigger>
          <TabsTrigger value="services">Service map</TabsTrigger>
        </TabsList>

        <TabsContent value="traces" className="mt-4">
          <TracesTable traces={list} loading={traces.isLoading} />
        </TabsContent>
        <TabsContent value="services" className="mt-4">
          <ServiceMapView map={services.data} loading={services.isLoading} />
        </TabsContent>
      </Tabs>
    </div>
  );
}

// ── Traces ──

function TracesTable({ traces, loading }: { traces: TraceSummary[]; loading: boolean }) {
  return (
    <Card>
      <CardContent className="p-0">
        {loading ? (
          <Skeleton className="m-4 h-64" />
        ) : traces.length === 0 ? (
          <div className="p-4">
            <EmptyState
              title="No traces yet"
              hint="Drive a provisioning or config request; instrumented services export OTLP traces to obs-ai."
            />
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Root operation</TableHead>
                <TableHead>Services</TableHead>
                <TableHead className="w-[90px] text-end">Spans</TableHead>
                <TableHead className="w-[110px] text-end">Duration</TableHead>
                <TableHead className="w-[90px]">Status</TableHead>
                <TableHead className="w-[110px] text-end">Inspect</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {traces.map((t) => (
                <TableRow key={t.traceId}>
                  <TableCell>
                    <div className="font-medium">{t.rootName || "—"}</div>
                    <div className="font-mono text-[11px] text-muted-foreground">{t.rootService}</div>
                  </TableCell>
                  <TableCell>
                    <div className="flex flex-wrap gap-1">
                      {t.services.map((s) => (
                        <span
                          key={s}
                          className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px]"
                          style={{ backgroundColor: serviceColor(s) + "22", color: serviceColor(s) }}
                        >
                          {s}
                        </span>
                      ))}
                    </div>
                  </TableCell>
                  <TableCell className="text-end font-mono tabular-nums">{t.spanCount}</TableCell>
                  <TableCell className="text-end font-mono tabular-nums">{round1(t.durationMs)} ms</TableCell>
                  <TableCell>
                    {t.hasError ? <StatusPill status="error" tone="crit" /> : <StatusPill status="ok" tone="ok" />}
                  </TableCell>
                  <TableCell className="text-end">
                    <TraceDetail traceId={t.traceId} summary={t} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}

interface DetailData {
  trace: Trace;
  analysis: Analysis;
  error?: string;
}

function TraceDetail({ traceId, summary }: { traceId: string; summary: TraceSummary }) {
  const [open, setOpen] = React.useState(false);
  const detail = useQuery({
    queryKey: ["obs.trace", traceId],
    queryFn: async () => (await (await fetch(`/api/observability/traces/${traceId}`)).json()) as DetailData,
    enabled: open,
  });

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          Inspect
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle className="font-mono text-sm">{summary.rootName}</DialogTitle>
          <DialogDescription>
            trace {traceId.slice(0, 16)}… · {summary.spanCount} spans · {round1(summary.durationMs)} ms ·{" "}
            {summary.services.join(", ")}
          </DialogDescription>
        </DialogHeader>
        {detail.isLoading ? (
          <Skeleton className="h-64" />
        ) : detail.data?.error ? (
          <ErrorBanner message="Could not load trace" hint={detail.data.error} />
        ) : detail.data ? (
          <div className="space-y-4">
            <Waterfall spans={detail.data.trace.spans} />
            <RcaPanel traceId={traceId} analysis={detail.data.analysis} />
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

function Waterfall({ spans }: { spans: Span[] }) {
  if (!spans || spans.length === 0) return <EmptyState title="No spans" hint="" />;
  const t0 = Math.min(...spans.map((s) => s.startTimeUnixNano));
  const total = Math.max(...spans.map((s) => s.endTimeUnixNano)) - t0 || 1;
  const depth = spanDepths(spans);
  const ordered = [...spans].sort((a, b) => a.startTimeUnixNano - b.startTimeUnixNano);

  return (
    <div className="space-y-1">
      <div className="mb-1 text-xs uppercase tracking-wide text-muted-foreground">Span waterfall</div>
      {ordered.map((s) => {
        const left = ((s.startTimeUnixNano - t0) / total) * 100;
        const width = Math.max((s.durationMs * 1e6) / total * 100, 0.6);
        const color = s.statusCode === 2 ? "#ef4444" : serviceColor(s.service);
        return (
          <div key={s.spanId} className="flex items-center gap-2 text-[11px]">
            <div className="w-48 shrink-0 truncate" style={{ paddingLeft: (depth[s.spanId] ?? 0) * 10 }}>
              <span className="font-mono" style={{ color: serviceColor(s.service) }}>
                {s.service}
              </span>{" "}
              <span className="text-muted-foreground">{s.name}</span>
            </div>
            <div className="relative h-3 flex-1 rounded bg-muted/40">
              <div
                className="absolute top-0 h-3 rounded"
                style={{ left: `${left}%`, width: `${width}%`, backgroundColor: color }}
                title={`${s.name} · ${round1(s.durationMs)}ms${s.statusMessage ? " · " + s.statusMessage : ""}`}
              />
            </div>
            <div className="w-16 shrink-0 text-end font-mono tabular-nums text-muted-foreground">
              {round1(s.durationMs)}ms
            </div>
          </div>
        );
      })}
    </div>
  );
}

interface RcaResult {
  analysis: Analysis;
  narrative: string;
  llm: { available: boolean; used: boolean; label: string };
  error?: string;
}

function RcaPanel({ traceId, analysis }: { traceId: string; analysis: Analysis }) {
  const [result, setResult] = React.useState<RcaResult | null>(null);
  const [busy, setBusy] = React.useState(false);

  async function ask() {
    setBusy(true);
    try {
      const res = await fetch("/api/observability/rca", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ traceId }),
      });
      setResult((await res.json()) as RcaResult);
    } finally {
      setBusy(false);
    }
  }

  const a = result?.analysis ?? analysis;
  return (
    <Card>
      <CardContent className="space-y-3 p-4">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2 text-sm font-medium">
            <Sparkles className="size-4 text-severity-info" /> AI root-cause
          </div>
          <Button size="sm" onClick={ask} disabled={busy}>
            {busy ? "Analyzing…" : "Analyze"}
          </Button>
        </div>

        {/* Deterministic grounding is always shown — the evidence the AI narrates. */}
        <p className="text-sm">{a.summary}</p>

        <div className="grid gap-3 md:grid-cols-2">
          <div>
            <div className="mb-1 text-xs uppercase tracking-wide text-muted-foreground">Critical path</div>
            <div className="space-y-1">
              {a.criticalPath.map((s, i) => (
                <div key={i} className="flex items-center justify-between text-[11px]">
                  <span>
                    <span className="font-mono" style={{ color: serviceColor(s.service) }}>
                      {s.service}
                    </span>{" "}
                    {s.name}
                  </span>
                  <span className="font-mono tabular-nums text-muted-foreground">{round1(s.selfMs)}ms self</span>
                </div>
              ))}
            </div>
          </div>
          <div>
            <div className="mb-1 text-xs uppercase tracking-wide text-muted-foreground">Errors</div>
            {a.errors && a.errors.length > 0 ? (
              a.errors.map((e, i) => (
                <div key={i} className="text-[11px]">
                  <Badge variant="destructive" className="mr-1">
                    {e.service}
                  </Badge>
                  <span className="text-muted-foreground">{e.name}</span>
                  {e.statusMessage ? <div className="font-mono text-severity-critical">{e.statusMessage}</div> : null}
                </div>
              ))
            ) : (
              <div className="text-[11px] text-muted-foreground">none</div>
            )}
          </div>
        </div>

        {result ? (
          result.narrative ? (
            <div className="rounded border border-severity-info/30 bg-severity-info/5 p-3 text-sm">
              <div className="mb-1 flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
                <Sparkles className="size-3" /> {result.llm.label}
              </div>
              {result.narrative}
            </div>
          ) : (
            <div className="text-[11px] text-muted-foreground">
              No LLM reachable ({result.llm.label}) — showing deterministic analysis only. Set PORTAL_LLM_* to enable
              the narrative.
            </div>
          )
        ) : null}
      </CardContent>
    </Card>
  );
}

// ── Service map ──

function ServiceMapView({ map, loading }: { map: ServiceMap | undefined; loading: boolean }) {
  if (loading) return <Skeleton className="h-64" />;
  if (!map || map.services.length === 0) {
    return (
      <Card>
        <CardContent className="p-4">
          <EmptyState title="No services observed" hint="Traces populate the service map as they arrive." />
        </CardContent>
      </Card>
    );
  }
  return (
    <div className="grid gap-4 md:grid-cols-2">
      <Card>
        <CardContent className="p-0">
          <div className="p-3 text-xs uppercase tracking-wide text-muted-foreground">Service health (RED)</div>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Service</TableHead>
                <TableHead className="text-end">Spans</TableHead>
                <TableHead className="text-end">p95</TableHead>
                <TableHead className="text-end">Err %</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {map.services.map((s) => (
                <TableRow key={s.service}>
                  <TableCell>
                    <span className="font-mono" style={{ color: serviceColor(s.service) }}>
                      {s.service}
                    </span>
                  </TableCell>
                  <TableCell className="text-end font-mono tabular-nums">{s.spans}</TableCell>
                  <TableCell className="text-end font-mono tabular-nums">{round1(s.p95Ms)}ms</TableCell>
                  <TableCell className="text-end font-mono tabular-nums">
                    {s.errorRate > 0 ? <span className="text-severity-critical">{s.errorRate}%</span> : "0%"}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>
      <Card>
        <CardContent className="p-0">
          <div className="flex items-center gap-2 p-3 text-xs uppercase tracking-wide text-muted-foreground">
            <GitFork className="size-3" /> Call edges
          </div>
          {map.edges.length === 0 ? (
            <div className="p-4">
              <EmptyState title="No cross-service calls" hint="" />
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>From → To</TableHead>
                  <TableHead className="text-end">Calls</TableHead>
                  <TableHead className="text-end">Errors</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {map.edges.map((e, i) => (
                  <TableRow key={i}>
                    <TableCell className="font-mono text-xs">
                      <span style={{ color: serviceColor(e.from) }}>{e.from}</span> →{" "}
                      <span style={{ color: serviceColor(e.to) }}>{e.to}</span>
                    </TableCell>
                    <TableCell className="text-end font-mono tabular-nums">{e.calls}</TableCell>
                    <TableCell className="text-end font-mono tabular-nums">
                      {e.errors > 0 ? <span className="text-severity-critical">{e.errors}</span> : 0}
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

// ── helpers ──

function spanDepths(spans: Span[]): Record<string, number> {
  const byId: Record<string, Span> = {};
  for (const s of spans) byId[s.spanId] = s;
  const depth: Record<string, number> = {};
  const compute = (s: Span): number => {
    const cached = depth[s.spanId];
    if (cached != null) return cached;
    const p = s.parentSpanId ? byId[s.parentSpanId] : undefined;
    const d = p ? compute(p) + 1 : 0;
    depth[s.spanId] = d;
    return d;
  };
  for (const s of spans) compute(s);
  return depth;
}

function percentile(xs: number[], p: number): number {
  if (xs.length === 0) return 0;
  const cp = [...xs].sort((a, b) => a - b);
  return cp[Math.min(cp.length - 1, Math.floor((p / 100) * (cp.length - 1)))] ?? 0;
}

function round1(n: number): number {
  return Math.round(n * 10) / 10;
}

function Tile({
  icon,
  label,
  value,
  loading,
}: {
  icon: React.ReactNode;
  label: string;
  value: number | string;
  loading: boolean;
}) {
  return (
    <Card>
      <CardContent className="space-y-1 p-4">
        <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
          {icon}
          {label}
        </div>
        {loading ? (
          <Skeleton className="h-8 w-16" />
        ) : (
          <div className="kpi-num text-2xl font-semibold tabular-nums">
            {typeof value === "number" ? formatNumber(value) : value}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
