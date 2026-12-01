import { env } from "@/lib/env";

/**
 * Client for the eSIM-lite sim-provisioning service — the SIM-side
 * personalization surface (routing indicator + SUCI calc info + the USIM
 * blob a card/eUICC is loaded with). This is the SIM half of the divide
 * from the network-side UDR provisioning.
 */
export interface SimProfile {
  iccid: string;
  imsi: string;
  eid?: string;
  state: string; // CREATED | RELEASED | DOWNLOADED | INSTALLED
  mcc: string;
  mnc: string;
  k: string; // redacted on read
  opType: "OPC" | "OP";
  opc: string; // redacted on read
  routingIndicator: string; // 1-4 digits (TS 23.003 §2.10)
  protectionScheme: string; // null | A | B
  hnPublicKeyId: number; // 0-255
  hnPublicKey?: string;
  // When set, the UDR push also seeds a default am-data slice + DNN session
  // (tester baseline defaults) so the SIM yields a registerable test UE.
  seedDefaultConnectivity?: boolean;
  createdAt?: string;
  updatedAt?: string;
  // UDR integration state: whether the credentials (K/OPc) have been pushed
  // to the UDR as an AuthenticationSubscription via the provisioning-gateway.
  udrProvisioned?: boolean;
  udrProvisionedAt?: string;
  udrError?: string;
}

const BASE = env.SIM_PROVISIONING_URL + "/api/esim";

async function sim<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, {
    ...init,
    headers: { accept: "application/json", ...(init?.headers ?? {}) },
    cache: "no-store",
  });
  if (!res.ok) {
    let detail = "";
    try {
      detail = ((await res.json()) as { error?: string }).error ?? "";
    } catch {
      /* non-JSON */
    }
    throw new Error(`sim-provisioning ${path} returned ${res.status}${detail ? ` — ${detail}` : ""}`);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const listProfiles = () => sim<SimProfile[]>("/profiles");
export const getProfile = (iccid: string) => sim<SimProfile>(`/profiles/${encodeURIComponent(iccid)}`);
export const getUsim = (iccid: string) =>
  sim<Record<string, unknown>>(`/profiles/${encodeURIComponent(iccid)}/usim`);
export const deleteProfile = (iccid: string) =>
  sim<void>(`/profiles/${encodeURIComponent(iccid)}`, { method: "DELETE" });
// provisionProfile (re-)pushes the SIM's credentials to the UDR (auth-only
// AuthenticationSubscription via the provisioning-gateway) — the retry path
// when the auto-push at create time could not reach the gateway.
export const provisionProfile = (iccid: string) =>
  sim<SimProfile>(`/profiles/${encodeURIComponent(iccid)}/provision`, { method: "POST" });
export const createProfile = (p: Partial<SimProfile>) =>
  sim<SimProfile>("/profiles", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(p),
  });
