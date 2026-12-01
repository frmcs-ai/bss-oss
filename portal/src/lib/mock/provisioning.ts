import { isoHoursAgo, isoMinutesAgo } from "./index";

export interface MockActivation {
  id: string;
  orderId: string;
  subscriberId?: string;
  ueId: string;
  state: "queued" | "writing" | "completed" | "failed" | "rolled-back";
  startedAt: string;
  finishedAt?: string;
  nudrSteps: { step: string; outcome: "ok" | "fail" | "pending"; ts?: string }[];
  errorCode?: string;
  /** Live RFs can be re-opened into their form for editing. */
  live?: boolean;
  /** Which form re-opens this activation. */
  kind?: "subscriber" | "policy" | "auth";
}

export const MOCK_ACTIVATIONS: MockActivation[] = [
  {
    id: "act-6001",
    orderId: "ord-3001",
    subscriberId: "sub-1011",
    ueId: "imsi-001010000001011",
    state: "completed",
    startedAt: isoMinutesAgo(140),
    finishedAt: isoMinutesAgo(138),
    nudrSteps: [
      { step: "PUT subscription-data/{ueId}/am-data", outcome: "ok", ts: isoMinutesAgo(140) },
      { step: "PUT subscription-data/{ueId}/smf-selection-data", outcome: "ok", ts: isoMinutesAgo(139) },
      { step: "PUT subscription-data/{ueId}/sm-data", outcome: "ok", ts: isoMinutesAgo(139) },
      { step: "Nudm Notify AMF", outcome: "ok", ts: isoMinutesAgo(138) },
    ],
  },
  {
    id: "act-6002",
    orderId: "ord-3004",
    subscriberId: "sub-1006",
    ueId: "imsi-001010000001006",
    state: "failed",
    startedAt: isoMinutesAgo(30),
    finishedAt: isoMinutesAgo(29),
    errorCode: "NUDR-WRITE-503",
    nudrSteps: [
      { step: "PUT subscription-data/{ueId}/am-data", outcome: "ok", ts: isoMinutesAgo(30) },
      { step: "PUT subscription-data/{ueId}/sm-data", outcome: "fail", ts: isoMinutesAgo(29) },
    ],
  },
  {
    id: "act-6003",
    orderId: "ord-3006",
    ueId: "imsi-001010000001020",
    state: "writing",
    startedAt: isoMinutesAgo(2),
    nudrSteps: [
      { step: "PUT subscription-data/{ueId}/am-data", outcome: "ok", ts: isoMinutesAgo(2) },
      { step: "PUT subscription-data/{ueId}/sm-data", outcome: "pending" },
    ],
  },
];

export interface MockDriftRecord {
  id: string;
  ueId: string;
  field: string;
  tmf638Value: string;
  nudrValue: string;
  detectedAt: string;
  resolution: "pending" | "auto-reconciled" | "ignored";
}

export const MOCK_DRIFT: MockDriftRecord[] = [
  {
    id: "drift-1",
    ueId: "imsi-001010000001003",
    field: "sessionAmbr.uplink",
    tmf638Value: "200 Mbps",
    nudrValue: "100 Mbps",
    detectedAt: isoHoursAgo(2),
    resolution: "pending",
  },
  {
    id: "drift-2",
    ueId: "imsi-001010000001006",
    field: "subscriberStatus",
    tmf638Value: "barred",
    nudrValue: "active",
    detectedAt: isoHoursAgo(4),
    resolution: "auto-reconciled",
  },
  {
    id: "drift-3",
    ueId: "imsi-001010000001010",
    field: "allowed-snssai",
    tmf638Value: "[1/0x000001, 2/0x00000a]",
    nudrValue: "[1/0x000001]",
    detectedAt: isoHoursAgo(8),
    resolution: "pending",
  },
];
