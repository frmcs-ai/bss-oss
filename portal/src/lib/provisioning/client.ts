import { env } from "@/lib/env";

/**
 * Thin client for the provisioning-gateway's TMF664 Resource Function
 * Activation north side. The portal drives subscriber provisioning
 * through it: characteristics in, Nudr writes (TS 29.505) out — the
 * SA5 posture where the OSS owns configuration, not hand-edited NFs.
 */
export interface Characteristic {
  name: string;
  value: unknown;
}

export interface ResourceFunction {
  id: string;
  href: string;
  name?: string;
  administrativeState: string;
  operationalState: string;
  resourceCharacteristic: Characteristic[];
  "@type"?: string;
}

export interface Nssai {
  sst: number;
  sd?: string;
  default?: boolean;
}

export interface SessionSpec {
  sst: number;
  sd?: string;
  dnn: string;
  sessionAmbrUplink?: string;
  sessionAmbrDownlink?: string;
  fiveQi: number;
  arpPriority: number;
  /** TS 29.571 Arp pre-emption; omitted = NOT_PREEMPT / NOT_PREEMPTABLE. */
  arpPreemptCap?: "MAY_PREEMPT" | "NOT_PREEMPT";
  arpPreemptVuln?: "PREEMPTABLE" | "NOT_PREEMPTABLE";
  chargingCharacteristics?: string;
  mps?: boolean;
  mcServiceIds?: string[];
}

/**
 * AuthenticationSubscription material (TS 29.505 §6.1.6.2.7) — the
 * 5G-AKA long-term key set. Write-only through the gateway: the RF
 * store redacts it, so it never reads back out of TMF664.
 */
export interface AuthSpec {
  authenticationMethod: "5G_AKA" | "EAP_AKA_PRIME" | "EAP_TLS";
  k: string; // 32 hex — 128-bit Milenage K (TS 35.205 §5)
  /** How `opc` is interpreted (TS 35.206 §4.1): OPC = per-subscriber OPc
   *  (stored verbatim); OP = operator-wide OP, from which the gateway
   *  derives OPc = AES_K(OP) ⊕ OP. Default OPC. */
  opType?: "OPC" | "OP";
  opc?: string; // 32 hex — OPc or OP per opType (TS 35.205 §8.3)
  sqn?: string; // 12 hex — 48-bit start SQN (TS 33.102 §C.1)
  amf?: string; // 4 hex (TS 33.102 §6.3.2)
  algorithmId?: string;
}

/**
 * One SM Policy Data rule (TS 29.519 SmPolicyDnnData): the operator's
 * per-DNN declaration the PCF reads to build the SmPolicyDecision the
 * SMF compiles into the session's PDR/QER/URR. This is the "which
 * service is allowed / QoS-metered / charged" control — provisioned as
 * policy intent, never as a runtime PFCP rule.
 */
export interface PolicySpec {
  sst: number;
  sd?: string;
  dnn: string;
  /** Service/app identifiers permitted on the DNN. */
  allowedServices?: string[];
  /** Authorized GBR (TS 29.571 BitRate, e.g. "5 Mbps"); set together. */
  gbrUplink?: string;
  gbrDownlink?: string;
  /** Online (quota / Nchf converged charging) metering. */
  online?: boolean;
  /** Offline (CDR) metering. */
  offline?: boolean;
}

/** The form payload the portal collects; mapped to characteristics here. */
export interface SubscriberRequest {
  supi: string;
  plmn: string;
  allowedNssai: Nssai[];
  ueAmbrUplink?: string;
  ueAmbrDownlink?: string;
  sessions?: SessionSpec[];
  auth?: AuthSpec;
  /** Per-service SM Policy Data (TS 29.519); may be provisioned alone. */
  policy?: PolicySpec[];
}

const BASE = env.PROVISIONING_GATEWAY_URL + "/tmf-api/resourceFunctionActivation/v4";

async function pgw<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, {
    ...init,
    headers: { accept: "application/json", ...(init?.headers ?? {}) },
    cache: "no-store",
  });
  if (!res.ok) {
    // TMF error body carries the reason — surface it to the operator.
    let detail = "";
    try {
      const body = (await res.json()) as { reason?: string; message?: string };
      detail = [body.reason, body.message].filter(Boolean).join(": ");
    } catch {
      /* non-JSON error body */
    }
    throw new Error(`provisioning-gateway ${path} returned ${res.status}${detail ? ` — ${detail}` : ""}`);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export function listResourceFunctions() {
  return pgw<ResourceFunction[]>("/resourceFunction");
}

/** Build the TMF664 characteristic list from a request. */
function buildCharacteristics(req: SubscriberRequest): Characteristic[] {
  const characteristics: Characteristic[] = [
    { name: "supi", value: req.supi },
    { name: "plmn", value: req.plmn },
    { name: "allowedNssai", value: req.allowedNssai },
  ];
  // sessions / policy are each optional: a subscriber activation carries
  // sessions; a policy-only activation carries policy. Never emit a
  // characteristic with an undefined value (the gateway rejects it).
  if (req.sessions?.length) characteristics.push({ name: "sessions", value: req.sessions });
  if (req.policy?.length) characteristics.push({ name: "policy", value: req.policy });
  if (req.ueAmbrUplink) characteristics.push({ name: "ueAmbrUplink", value: req.ueAmbrUplink });
  if (req.ueAmbrDownlink) characteristics.push({ name: "ueAmbrDownlink", value: req.ueAmbrDownlink });
  if (req.auth) characteristics.push({ name: "auth", value: req.auth });
  return characteristics;
}

export function createSubscriber(req: SubscriberRequest, provRef?: string) {
  return pgw<ResourceFunction>("/resourceFunction", {
    method: "POST",
    headers: {
      "content-type": "application/json",
      ...(provRef ? { "X-Provenance-Ref": provRef } : {}),
    },
    body: JSON.stringify({
      name: `subscriber ${req.supi}`,
      "@type": "ResourceFunction",
      resourceCharacteristic: buildCharacteristics(req),
    }),
  });
}

/** Read one activation's resourceFunction (for re-opening into a form). */
export function getResourceFunction(id: string) {
  return pgw<ResourceFunction>(`/resourceFunction/${encodeURIComponent(id)}`);
}

/**
 * PATCH an existing activation — the gateway replaces its characteristic
 * set and re-provisions (UPSERT semantics on the Nudr side make this a
 * converging operation).
 */
export function updateResourceFunction(id: string, req: SubscriberRequest, provRef?: string) {
  return pgw<ResourceFunction>(`/resourceFunction/${encodeURIComponent(id)}`, {
    method: "PATCH",
    headers: {
      "content-type": "application/json",
      ...(provRef ? { "X-Provenance-Ref": provRef } : {}),
    },
    body: JSON.stringify({
      "@type": "ResourceFunction",
      resourceCharacteristic: buildCharacteristics(req),
    }),
  });
}

/** Pull a named characteristic out of an RF (values are raw JSON). */
export function characteristic<T>(rf: ResourceFunction, name: string): T | undefined {
  const c = rf.resourceCharacteristic?.find((x) => x.name === name);
  return c?.value as T | undefined;
}
