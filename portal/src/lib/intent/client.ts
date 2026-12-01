import { env } from "@/lib/env";

/**
 * Thin client for the intent-oss TMF921 / TS 28.312 north side
 * (basePath /tmf-api/intent/v4). The copilot's apply step posts here.
 */

export interface Scope {
  sst: number;
  sd?: string;
  dnn?: string;
}

export interface Target {
  operator: "lte" | "gte";
  value: number;
  unit?: string;
}

/** One intentExpectation — networkKpi shape (the copilot's output). */
export interface Expectation {
  id: string;
  expectationType: "networkKpi" | "service";
  scope?: Scope;
  kpi?: string;
  promql?: string;
  target?: Target;
  serviceSpecId?: string;
  characteristics?: Record<string, unknown>;
}

export interface IntentCreate {
  name?: string;
  intentExpectation: Expectation[];
}

export interface Intent extends IntentCreate {
  id: string;
  href?: string;
  state: string;
  creationDate: string;
  lastUpdate: string;
}

const BASE = env.INTENT_OSS_URL + "/tmf-api/intent/v4";

async function io<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, {
    ...init,
    headers: { accept: "application/json", ...(init?.headers ?? {}) },
    cache: "no-store",
  });
  if (!res.ok) {
    let detail = "";
    try {
      const b = (await res.json()) as { reason?: string; message?: string };
      detail = [b.reason, b.message].filter(Boolean).join(": ");
    } catch {
      /* non-JSON */
    }
    throw new Error(`intent-oss ${path} returned ${res.status}${detail ? ` — ${detail}` : ""}`);
  }
  return (await res.json()) as T;
}

export function listIntents() {
  return io<Intent[]>("/intent");
}

export function createIntent(body: IntentCreate) {
  return io<Intent>("/intent", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body),
  });
}
