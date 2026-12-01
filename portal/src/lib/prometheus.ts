import { env } from "@/lib/env";

export interface InstantResult {
  metric: Record<string, string>;
  value: [number, string];
}

export interface RangeResult {
  metric: Record<string, string>;
  values: Array<[number, string]>;
}

interface PromResponse<T> {
  status: "success" | "error";
  data?: { resultType: string; result: T[] };
  errorType?: string;
  error?: string;
}

async function promFetch<T>(path: string, params: URLSearchParams): Promise<T[]> {
  const url = `${env.PROMETHEUS_URL}${path}?${params}`;
  const res = await fetch(url, { cache: "no-store" });
  if (!res.ok) throw new Error(`prometheus ${path} returned ${res.status}`);
  const json = (await res.json()) as PromResponse<T>;
  if (json.status !== "success" || !json.data) {
    throw new Error(json.error ?? `prometheus ${path} returned ${json.status}`);
  }
  return json.data.result;
}

export function query(promQL: string) {
  const params = new URLSearchParams({ query: promQL });
  return promFetch<InstantResult>("/api/v1/query", params);
}

export function queryRange(promQL: string, startSec: number, endSec: number, stepSec: number) {
  const params = new URLSearchParams({
    query: promQL,
    start: String(startSec),
    end: String(endSec),
    step: String(stepSec),
  });
  return promFetch<RangeResult>("/api/v1/query_range", params);
}

export function singleValue(result: InstantResult[] | undefined): number | null {
  if (!result || result.length === 0) return null;
  const head = result[0];
  if (!head) return null;
  const raw = head.value[1];
  const num = Number(raw);
  return Number.isFinite(num) ? num : null;
}
