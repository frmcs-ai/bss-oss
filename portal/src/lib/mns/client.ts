import { env } from "@/lib/env";

/**
 * Thin client for the 3GPP TS 28.532 MnS producer exposed by
 * deploy/helm/charts/mns-northbound/. Only the Fault MnS surface is
 * used by the NOC today; perf and provisioning land later.
 */
export interface Alarm {
  alarmId: string;
  notificationType:
    | "notifyNewAlarm"
    | "notifyAckStateChanged"
    | "notifyClearedAlarm"
    | "notifyChangedAlarm";
  alarmRaisedTime: string;
  alarmChangedTime?: string;
  alarmClearedTime?: string;
  perceivedSeverity: "critical" | "major" | "minor" | "warning" | "indeterminate" | "cleared";
  probableCause: string;
  specificProblem?: string;
  eventType?: string;
  objectInstance: string;
  ackState?: "acknowledged" | "unacknowledged";
  ackUserId?: string;
  additionalText?: string;
}

const BASE = env.MNS_NORTHBOUND_URL + "/3GPPManagement";

async function mns<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(BASE + path, {
    ...init,
    headers: { accept: "application/json", ...(init?.headers ?? {}) },
    cache: "no-store",
  });
  if (!res.ok) throw new Error(`mns-northbound ${path} returned ${res.status}`);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

// ── Fault MnS (TS 28.532 §11.2) ─────────────────────────────────────
// Server surface: GET/POST /FaultMnS/alarms, PATCH /FaultMnS/alarms/{id}
// (ack). Earlier client generations used /alarms + /ackState /clearance
// sub-resources the producer never served — every call 404'd.

export function listAlarms(params?: { severity?: string; cleared?: boolean }) {
  const qs = new URLSearchParams();
  if (params?.severity) qs.set("perceivedSeverity", params.severity);
  if (params?.cleared === false) qs.set("notClearedOnly", "true");
  const q = qs.toString();
  return mns<Alarm[]>("/FaultMnS/alarms" + (q ? `?${q}` : ""));
}

export function ackAlarm(alarmId: string, userId: string, note?: string) {
  return mns<Alarm>(`/FaultMnS/alarms/${encodeURIComponent(alarmId)}`, {
    method: "PATCH",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ ackState: "acknowledged", ackUserId: userId, additionalText: note }),
  });
}

/**
 * This MnS generation has no clearance op (alarms clear from the
 * producer side, TS 28.532 §11.2.1.1.7 notifyClearedAlarm). Surface
 * that honestly instead of 404ing.
 */
export function clearAlarm(_alarmId: string, _userId: string, _reason?: string): Promise<never> {
  return Promise.reject(
    new Error(
      "manual alarm clearance is not supported by this MnS generation — alarms clear when the producer emits notifyClearedAlarm",
    ),
  );
}

// ── Provisioning MnS (TS 28.532 §12) — generic MOI registry ─────────
// createMOI / modifyMOIAttributes collapse onto idempotent PUT; the
// portal's TS 28.541 schema layer (lib/nrm/schema.ts) supplies the
// class semantics.

export interface MOI {
  className: string;
  id: string;
  attributes: Record<string, unknown>;
  created: string;
  updated: string;
}

export function listMOIs(className: string) {
  return mns<MOI[]>(`/ProvMnS/${encodeURIComponent(className)}`);
}

export function getMOI(className: string, id: string) {
  return mns<MOI>(`/ProvMnS/${encodeURIComponent(className)}/${encodeURIComponent(id)}`);
}

export function putMOI(className: string, id: string, attributes: Record<string, unknown>) {
  return mns<MOI>(`/ProvMnS/${encodeURIComponent(className)}/${encodeURIComponent(id)}`, {
    method: "PUT",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(attributes),
  });
}

export function deleteMOI(className: string, id: string) {
  return mns<void>(`/ProvMnS/${encodeURIComponent(className)}/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}
