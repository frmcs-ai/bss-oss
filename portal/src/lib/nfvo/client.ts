import { env } from "@/lib/env";

/**
 * Thin client for the nfvo-adapter OSS service, which fronts the
 * ETSI SOL 005 / Argo CD deployment surface for 5G/6G NFs. The portal
 * uses it to render rollout status and to drive scale / sync / rollback
 * from the Admin persona's "NF Deployments" view.
 */
export type SyncStatus = "Synced" | "OutOfSync" | "Unknown";
export type HealthStatus = "Healthy" | "Progressing" | "Degraded" | "Missing" | "Unknown";

export interface NF {
  id: string;
  name: string;
  nfType: string;
  namespace: string;
  kind: string;
  desired: number;
  ready: number;
  updated: number;
  available: number;
  image: string;
  argoApp: string;
  syncStatus: SyncStatus;
  healthStatus: HealthStatus;
  generation: number;
}

const BASE = env.NFVO_ADAPTER_URL + "/nfvo/v1";

async function nfvo<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, {
    ...init,
    headers: { accept: "application/json", ...(init?.headers ?? {}) },
    cache: "no-store",
  });
  if (!res.ok) throw new Error(`nfvo-adapter ${path} returned ${res.status}`);
  return (await res.json()) as T;
}

export function listNFs() {
  return nfvo<{ nfs: NF[] }>("/nfs").then((r) => r.nfs);
}

export function scaleNF(namespace: string, name: string, replicas: number, reason: string) {
  return nfvo<void>(
    `/nfs/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/scale`,
    {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ replicas, reason }),
    },
  );
}

export function syncApp(app: string, reason: string) {
  return nfvo<void>(`/apps/${encodeURIComponent(app)}/sync`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ reason }),
  });
}

export function rollbackApp(app: string, revision: number | undefined, reason: string) {
  return nfvo<void>(`/apps/${encodeURIComponent(app)}/rollback`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ revision, reason }),
  });
}

/**
 * Aggregate sync/health for an Argo Application from the NF list — the
 * adapter exposes per-NF argoApp + sync/health but no GET /apps/{name},
 * so we roll the member NFs up: OutOfSync if any member is, Degraded if
 * any is; deployed = at least one member and all Synced.
 */
export interface AppStatus {
  app: string;
  members: number;
  syncStatus: SyncStatus;
  healthStatus: HealthStatus;
  deployed: boolean;
}

export async function getAppStatus(app: string): Promise<AppStatus> {
  const nfs = (await listNFs()).filter((n) => n.argoApp === app);
  const anySync = (s: SyncStatus) => nfs.some((n) => n.syncStatus === s);
  const anyHealth = (h: HealthStatus) => nfs.some((n) => n.healthStatus === h);
  const syncStatus: SyncStatus = nfs.length === 0
    ? "Unknown"
    : anySync("OutOfSync")
      ? "OutOfSync"
      : anySync("Unknown")
        ? "Unknown"
        : "Synced";
  const healthStatus: HealthStatus = nfs.length === 0
    ? "Missing"
    : anyHealth("Degraded")
      ? "Degraded"
      : anyHealth("Progressing")
        ? "Progressing"
        : anyHealth("Missing")
          ? "Missing"
          : "Healthy";
  return {
    app,
    members: nfs.length,
    syncStatus,
    healthStatus,
    deployed: nfs.length > 0 && syncStatus === "Synced",
  };
}
