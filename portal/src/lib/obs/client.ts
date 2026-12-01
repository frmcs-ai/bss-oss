import { env } from "@/lib/env";

/**
 * Thin client for the obs-ai OSS service — the estate's lean OpenTelemetry
 * backend. It fronts OTLP-ingested distributed traces (query + waterfall), a
 * service map (RED + call edges), and a deterministic root-cause analysis the
 * AI RCA copilot grounds on. Powers the NOC → Observability view.
 */

export interface Span {
  traceId: string;
  spanId: string;
  parentSpanId?: string;
  name: string;
  service: string;
  kind: number; // OTLP SpanKind: 1 internal, 2 server, 3 client
  startTimeUnixNano: number;
  endTimeUnixNano: number;
  attributes?: Record<string, string>;
  statusCode: number; // 0 unset, 1 ok, 2 error
  statusMessage?: string;
  durationMs: number;
}

export interface TraceSummary {
  traceId: string;
  rootService: string;
  rootName: string;
  startTimeUnixNano: number;
  durationMs: number;
  spanCount: number;
  errorCount: number;
  services: string[];
  hasError: boolean;
}

export interface Trace {
  traceId: string;
  spans: Span[];
}

export interface SpanRef {
  spanId: string;
  service: string;
  name: string;
  durationMs: number;
  selfMs: number;
  statusMessage?: string;
  error: boolean;
}

export interface Analysis {
  traceId: string;
  rootService: string;
  rootName: string;
  durationMs: number;
  spanCount: number;
  services: string[];
  errorCount: number;
  criticalPath: SpanRef[];
  slowest?: SpanRef;
  errors?: SpanRef[];
  summary: string;
}

export interface ServiceStat {
  service: string;
  spans: number;
  errors: number;
  avgMs: number;
  p95Ms: number;
  errorRate: number;
}

export interface Edge {
  from: string;
  to: string;
  calls: number;
  errors: number;
}

export interface ServiceMap {
  services: ServiceStat[];
  edges: Edge[];
  traces: number;
}

const BASE = env.OBS_AI_URL + "/api/obs";

async function obs<T>(path: string): Promise<T> {
  const res = await fetch(BASE + path, { headers: { accept: "application/json" }, cache: "no-store" });
  if (!res.ok) throw new Error(`obs-ai ${path} returned ${res.status}`);
  return (await res.json()) as T;
}

export function listTraces(limit = 100) {
  return obs<{ traces: TraceSummary[] }>(`/traces?limit=${limit}`).then((r) => r.traces ?? []);
}

export function getTrace(id: string) {
  return obs<Trace>(`/traces/${encodeURIComponent(id)}`);
}

export function analyzeTrace(id: string) {
  return obs<Analysis>(`/analyze/${encodeURIComponent(id)}`);
}

export function getServiceMap() {
  return obs<ServiceMap>("/services");
}
