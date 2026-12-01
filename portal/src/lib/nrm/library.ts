/**
 * Reusable design-time building blocks — PLMNs and slices (S-NSSAI) —
 * that the operator defines once and *attaches* to NFs, instead of
 * re-typing JSON on every function. Persisted as MnS managed objects
 * (the Provisioning MnS is generic), under two portal convenience
 * classes so they survive and are shared across the estate:
 *   PlmnDef   id "plmn-<mcc><mnc>"    attrs {mcc, mnc, label}
 *   SnssaiDef id "snssai-<sst>-<sd>"  attrs {sst, sd, label, sliceType}
 * These are NOT 3GPP IOCs — they're the portal's library layer; their
 * values materialise into real TS 28.541 attributes (pLMNIdList,
 * snssaiList, …) when attached and saved.
 */

export const PLMN_CLASS = "PlmnDef";
export const SNSSAI_CLASS = "SnssaiDef";
export const TAC_CLASS = "TacDef";
export const DNN_CLASS = "DnnDef";
export const SERVICE_CLASS = "ServiceDef";
export const CHARGING_CLASS = "ChargingProfileDef";
export const URSP_CLASS = "UrspRuleDef";

/** The building-block kinds, in Building-Blocks display order. One source
 *  of truth for the picker/hook/API kind unions. */
export type LibKind = "plmn" | "snssai" | "tac" | "dnn" | "service" | "charging" | "ursp";
export const LIB_KINDS: LibKind[] = ["plmn", "snssai", "tac", "dnn", "service", "charging", "ursp"];

/** kind → MnS managed-object class. */
export const LIB_CLASS: Record<LibKind, string> = {
  plmn: PLMN_CLASS,
  snssai: SNSSAI_CLASS,
  tac: TAC_CLASS,
  dnn: DNN_CLASS,
  service: SERVICE_CLASS,
  charging: CHARGING_CLASS,
  ursp: URSP_CLASS,
};

export interface Plmn {
  id: string;
  mcc: string;
  mnc: string;
  label?: string;
}

export interface Snssai {
  id: string;
  sst: number;
  sd?: string;
  label?: string;
  sliceType?: string; // eMBB | URLLC | MIoT | custom (informational)
}

export interface Tac {
  id: string;
  code: string; // 3-byte hex, e.g. "000001"
  label?: string; // friendly name, e.g. "Downtown"
  area?: string; // location/area, e.g. "City Center"
}

export interface Dnn {
  id: string;
  name: string; // e.g. "internet"
  label?: string;
  ipv4Pool?: string; // e.g. "10.45.0.0/16"
  dns?: string; // primary DNS
}

export interface Service {
  id: string;
  name: string; // the service identifier used in TS 29.519 allowedServices, e.g. "mcptt"
  label?: string; // friendly name, e.g. "MCPTT — push-to-talk"
  category?: string; // MCX | data | IMS | voice | other (informational grouping)
  // QoS definition — the standardized 5QI characteristics (TS 23.501
  // Table 5.7.4-1), aligned to the core's PCC service catalogue
  // (mmt-studio-5g6g-private/core db/seed/services.go). Definitional
  // metadata: the operator sees a service's QoS when attaching it, and
  // GBR values inform the authorized bit-rate on a policy rule.
  fiveQi?: number; // default 5QI
  resourceType?: string; // GBR | NonGBR
  arpPriority?: number; // ARP priority level 1..15
  gbrDlKbps?: number; // guaranteed bit rate downlink (kbps) — GBR services
  gbrUlKbps?: number;
  mbrDlKbps?: number; // maximum bit rate downlink (kbps)
  mbrUlKbps?: number;
}

export function plmnId(mcc: string, mnc: string): string {
  return `plmn-${mcc}${mnc}`;
}
export function snssaiId(sst: number, sd?: string): string {
  return sd ? `snssai-${sst}-${sd}` : `snssai-${sst}`;
}
export function tacId(code: string): string {
  return `tac-${code}`;
}
export function dnnId(name: string): string {
  return `dnn-${name}`;
}
export function serviceId(name: string): string {
  return `service-${name}`;
}

/** Service categories (informational grouping for the library UI). */
export const SERVICE_CATEGORIES = ["MCX", "data", "IMS", "voice", "other"];

/** 5QI resource types (TS 23.501 §5.7.3.1). */
export const RESOURCE_TYPES = ["GBR", "NonGBR"];

// ── Charging profile (TS 32.255 / 32.290 CHF converged charging) ─────
export interface ChargingProfile {
  id: string;
  name: string;
  chargingMethod?: string; // online | offline
  ratingGroup?: number; // charging key, 1..4294967295
  measVolume?: boolean; // measure volume
  measDuration?: boolean; // measure time
  volQuotaMb?: number; // granted volume quota (MB)
  timeQuotaMin?: number; // granted time quota (minutes)
  finalUnitAction?: string; // terminate | redirect | restrict (on quota exhaust)
  redirectUrl?: string; // for finalUnitAction=redirect
}

export function chargingId(name: string): string {
  return `charging-${name}`;
}
export const CHARGING_METHODS = ["online", "offline"];
export const FINAL_UNIT_ACTIONS = ["", "terminate", "redirect", "restrict"];

// ── URSP rule (TS 23.503 §6.6 — UE Route Selection Policy) ───────────
// Simplified single-descriptor form: one traffic descriptor → one route
// selection descriptor. Steers matching app/DNN traffic onto a slice.
export interface UrspRule {
  id: string;
  name: string;
  precedence?: number; // 0..255 (lower evaluated first)
  trafficType?: string; // app_id | dnn | fqdn | ip_3tuple | domain | conn_cap
  trafficValue?: string; // the descriptor value (e.g. "mcptt", "internet")
  sst?: number; // route → slice
  sd?: string;
  dnn?: string; // route → DNN
  pduSessionType?: string; // IPv4 | IPv6 | IPv4v6 | Unstructured
  accessType?: string; // 3GPP | non-3GPP | any
}

export function urspId(name: string): string {
  return `ursp-${name}`;
}
export const URSP_MATCH_TYPES = ["app_id", "dnn", "fqdn", "ip_3tuple", "domain", "conn_cap"];
export const PDU_SESSION_TYPES = ["IPv4", "IPv6", "IPv4v6", "Unstructured"];
export const ACCESS_TYPES = ["any", "3GPP", "non-3GPP"];

/** Standard slice/service types (GSMA GST) → default SST (TS 23.501 §5.15.2.2). */
export const SLICE_TYPES: { name: string; sst: number }[] = [
  { name: "eMBB", sst: 1 },
  { name: "URLLC", sst: 2 },
  { name: "MIoT", sst: 3 },
  { name: "V2X", sst: 4 },
];

/** Estate-default library, seeded on first load if the MnS is empty. */
export const DEFAULT_PLMNS: Omit<Plmn, "id">[] = [{ mcc: "001", mnc: "01", label: "FRMCS test PLMN" }];
export const DEFAULT_SNSSAIS: Omit<Snssai, "id">[] = [
  { sst: 1, sd: "000001", label: "Mission-critical (FRMCS)", sliceType: "URLLC" },
  { sst: 2, sd: "000002", label: "Broadband", sliceType: "eMBB" },
  { sst: 3, sd: "000003", label: "IoT / telemetry", sliceType: "MIoT" },
];
export const DEFAULT_TACS: Omit<Tac, "id">[] = [
  { code: "000001", label: "FRMCS default", area: "Corridor" },
];
export const DEFAULT_DNNS: Omit<Dnn, "id">[] = [
  { name: "internet", label: "Public internet", ipv4Pool: "10.45.0.0/16", dns: "8.8.8.8" },
];
// Seeded from the core's standardized PCC service catalog (TS 23.501
// Table 5.7.4-1 / TS 23.280 for the MCX 5QIs) so the library's QoS
// matches what the SMF/PCF actually enforce.
export const DEFAULT_SERVICES: Omit<Service, "id">[] = [
  { name: "mcptt", label: "MCPTT — push-to-talk", category: "MCX", fiveQi: 65, resourceType: "GBR", arpPriority: 1, gbrDlKbps: 24, gbrUlKbps: 24, mbrDlKbps: 64, mbrUlKbps: 64 },
  { name: "mcvideo", label: "MCVideo", category: "MCX", fiveQi: 67, resourceType: "GBR", arpPriority: 2, gbrDlKbps: 500, gbrUlKbps: 500, mbrDlKbps: 2000, mbrUlKbps: 2000 },
  { name: "mcdata", label: "MCData — short data / file", category: "MCX", fiveQi: 69, resourceType: "NonGBR", arpPriority: 3 },
  { name: "ims", label: "IMS signalling", category: "IMS", fiveQi: 5, resourceType: "NonGBR", arpPriority: 1 },
  { name: "internet", label: "Public internet", category: "data", fiveQi: 9, resourceType: "NonGBR", arpPriority: 9 },
];
export const DEFAULT_CHARGING: Omit<ChargingProfile, "id">[] = [
  { name: "mcx_online", chargingMethod: "online", ratingGroup: 100, measVolume: true, measDuration: true, finalUnitAction: "terminate" },
  { name: "data_offline", chargingMethod: "offline", ratingGroup: 9, measVolume: true },
];
export const DEFAULT_URSP: Omit<UrspRule, "id">[] = [
  { name: "mcx-to-mc-slice", precedence: 10, trafficType: "app_id", trafficValue: "mcptt", sst: 1, sd: "000001", dnn: "mcx", pduSessionType: "IPv4v6", accessType: "3GPP" },
  { name: "internet-default", precedence: 250, trafficType: "dnn", trafficValue: "internet", sst: 3, sd: "000003", dnn: "internet", pduSessionType: "IPv4v6", accessType: "any" },
];

// ── shapes as they appear inside real TS 28.541 attributes ──────────
export interface PlmnRef {
  mcc: string;
  mnc: string;
}
export interface SnssaiRef {
  sst: number;
  sd?: string;
}

export function plmnToRef(p: Plmn): PlmnRef {
  return { mcc: p.mcc, mnc: p.mnc };
}
export function snssaiToRef(s: Snssai): SnssaiRef {
  return s.sd ? { sst: s.sst, sd: s.sd } : { sst: s.sst };
}

/** Match a ref back to a library entry (for rendering attached chips). */
export function refKeyPlmn(r: PlmnRef): string {
  return `${r.mcc}-${r.mnc}`;
}
export function refKeySnssai(r: SnssaiRef): string {
  return r.sd ? `${r.sst}-${r.sd}` : `${r.sst}`;
}
