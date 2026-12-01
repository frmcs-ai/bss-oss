import { readFile } from "node:fs/promises";
import { env } from "@/lib/env";

export const RELEASE_SCHEMA = "mmt.release-manifest/v1";
export const PLAN_SCHEMA = "mmt.deployment-plan/v1";

export interface EvidenceRef {
  uri: string;
  sha256: string;
}
export interface SignatureRef extends EvidenceRef {
  kind: "cosign-bundle" | "cms-detached";
}
export interface SpecEvidence {
  document: string;
  version: string;
  repoPath: string;
  sha256: string;
}
export interface Artifact {
  name: string;
  role: string;
  kind: "oci" | "archive";
  uri: string;
  digest: string;
  signature: SignatureRef;
  sbom: EvidenceRef;
  provenance: EvidenceRef;
  configSchema: string;
  stateSchema: string;
  sourceCommit: string;
  patchSetSHA256: string;
}
export interface ReleaseManifest {
  schemaVersion: string;
  id: string;
  version: string;
  product: string;
  createdAt: string;
  createdBy: string;
  artifacts: Artifact[];
  specs: SpecEvidence[];
  notes?: string;
}
export interface Target {
  kind: "gnb" | "application";
  domainId: string;
  ids: string[];
}
export interface DeploymentPlan {
  schemaVersion: string;
  id: string;
  manifestId: string;
  executorId: string;
  targets: Target[];
  window: { notBefore: string; notAfter: string };
  rollout: { canaryCount: number; waveSize: number; maxParallel: number; autoPromote: boolean };
  gates: {
    requirePreflight: boolean;
    requireSnapshot: boolean;
    interfaces: string[];
    requireOneUE: boolean;
    soakSeconds: number;
    maxErrorRate: number;
    maxActiveFaults: number;
  };
  rollback: { onGateFailure: boolean; restoreSnapshot: boolean; deadlineSeconds: number };
  changeRef: string;
  createdBy: string;
  createdAt: string;
  approval?: { approvedBy: string; approvedAt: string; reason: string };
}
export type CreatePlanInput = Omit<DeploymentPlan, "id" | "createdBy" | "createdAt" | "approval">;
export type ExecutionState =
  | "DISPATCHING"
  | "DISPATCH_UNKNOWN"
  | "VALIDATING"
  | "STAGING"
  | "CANARY"
  | "SOAKING"
  | "PROGRESSING"
  | "PAUSED"
  | "COMPLETED"
  | "ROLLING_BACK"
  | "ROLLED_BACK"
  | "FAILED"
  | "ABORTED";
export interface ExecutionEvent {
  at: string;
  state: string;
  target?: string;
  message: string;
}
export interface DeploymentExecution {
  schemaVersion: string;
  id: string;
  planId: string;
  manifestId: string;
  executorId: string;
  externalRef?: string;
  state: ExecutionState;
  createdAt: string;
  updatedAt: string;
  events: ExecutionEvent[];
}
export type ExecutionAction = "pause" | "resume" | "promote" | "rollback" | "abort";
export interface SoftwareInventoryItem {
  kind: "gnb" | "application";
  domainId: string;
  id: string;
  desiredManifestId: string;
  observedManifestId: string;
  health: "HEALTHY" | "DEGRADED" | "UNKNOWN";
  drift: boolean;
  lastObservedAt: string;
  components: { role: string; version: string; digest: string }[];
}

async function serviceToken(): Promise<string> {
  const token = (await readFile(env.SWLCM_API_TOKEN_FILE, "utf8")).trim();
  if (token.length < 32 || /\s/.test(token)) throw new Error("SWLCM service credential is invalid");
  return token;
}

async function swlcm<T>(actor: string, path: string, init?: RequestInit): Promise<T> {
  const token = await serviceToken();
  const response = await fetch(env.SWLCM_URL + "/api/lcm" + path, {
    ...init,
    headers: {
      accept: "application/json",
      authorization: `Bearer ${token}`,
      "x-operator-id": actor,
      ...(init?.headers ?? {}),
    },
    cache: "no-store",
  });
  if (!response.ok) {
    let message = `SwLCM ${path} returned ${response.status}`;
    try {
      const body = (await response.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      /* bounded service error */
    }
    throw new Error(message);
  }
  return (await response.json()) as T;
}

const json = (body: unknown): RequestInit => ({
  method: "POST",
  headers: { "content-type": "application/json" },
  body: JSON.stringify(body),
});

export const listExecutors = (actor: string) =>
  swlcm<{ executors: string[] }>(actor, "/executors").then((v) => v.executors);
export const getSoftwareInventory = (actor: string) =>
  swlcm<{ schemaVersion: string; items: SoftwareInventoryItem[] }>(actor, "/inventory").then(
    (value) => value.items,
  );
export const listReleases = (actor: string) =>
  swlcm<{ releases: ReleaseManifest[] }>(actor, "/releases").then((v) => v.releases);
export const registerRelease = (actor: string, release: ReleaseManifest) =>
  swlcm<ReleaseManifest>(actor, "/releases", json(release));
export const listPlans = (actor: string) =>
  swlcm<{ plans: DeploymentPlan[] }>(actor, "/plans").then((v) => v.plans);
export const createPlan = (actor: string, plan: CreatePlanInput) =>
  swlcm<DeploymentPlan>(actor, "/plans", json(plan));
export const approvePlan = (actor: string, id: string, reason: string) =>
  swlcm<DeploymentPlan>(actor, `/plans/${encodeURIComponent(id)}/approve`, json({ reason }));
export const executePlan = (actor: string, id: string) =>
  swlcm<DeploymentExecution>(actor, `/plans/${encodeURIComponent(id)}/execute`, { method: "POST" });
export const listExecutions = (actor: string) =>
  swlcm<{ executions: DeploymentExecution[] }>(actor, "/executions").then((v) => v.executions);
export const getExecution = (actor: string, id: string) =>
  swlcm<DeploymentExecution>(actor, `/executions/${encodeURIComponent(id)}`);
export const controlExecution = (actor: string, id: string, action: ExecutionAction) =>
  swlcm<DeploymentExecution>(actor, `/executions/${encodeURIComponent(id)}/${action}`, {
    method: "POST",
  });
