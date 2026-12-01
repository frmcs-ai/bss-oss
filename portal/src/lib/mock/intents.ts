import { isoDaysAgo, isoHoursAgo } from "./index";

export type IntentLifecycle =
  | "received"
  | "compiled"
  | "deployed"
  | "fulfilled"
  | "degraded"
  | "retired"
  | "conflict";

export interface MockIntent {
  id: string;
  name: string;
  state: IntentLifecycle;
  owner: "noc" | "care" | "b2b";
  description: string;
  expression: string;
  targetSlice?: { sst: string; sd: string };
  createdAt: string;
  updatedAt: string;
  conflictsWith?: string[];
  kpis?: { name: string; target: string; current: string }[];
}

export const MOCK_INTENTS: MockIntent[] = [
  {
    id: "int-8001",
    name: "Stadium event — boost slice 1/000001",
    state: "fulfilled",
    owner: "noc",
    description: "Event-driven UE-AMBR uplift during scheduled stadium event.",
    expression: "ASSURE service_quality FOR slice (sst=1, sd=0x000001) UE_AMBR_DL >= 200Mbps DURING 2026-05-25T18:00Z..2026-05-25T23:00Z",
    targetSlice: { sst: "1", sd: "0x000001" },
    createdAt: isoDaysAgo(2),
    updatedAt: isoHoursAgo(1),
    kpis: [
      { name: "UE-AMBR DL p50", target: "≥ 200 Mbps", current: "240 Mbps" },
      { name: "PDU success rate", target: "≥ 99.5%", current: "99.7%" },
    ],
  },
  {
    id: "int-8002",
    name: "IoT slice fairness",
    state: "deployed",
    owner: "b2b",
    description: "Cap per-SIM uplink to 200 kbps to keep pool fair.",
    expression: "ENFORCE per_sim_ambr UL <= 200kbps ON slice (sst=2, sd=0x00000a)",
    targetSlice: { sst: "2", sd: "0x00000a" },
    createdAt: isoDaysAgo(10),
    updatedAt: isoHoursAgo(12),
    kpis: [{ name: "p95 uplink", target: "≤ 200 kbps", current: "182 kbps" }],
  },
  {
    id: "int-8003",
    name: "Critical alarm response",
    state: "deployed",
    owner: "noc",
    description: "Auto-scale charging-mediation online path on prolonged p99 breach.",
    expression: "WHEN cm:nchf_ccr_p99{path=\"online\"} > 0.1 FOR 5m THEN SCALE deployment/charging-mediation-online +2",
    createdAt: isoDaysAgo(45),
    updatedAt: isoHoursAgo(30),
    kpis: [{ name: "p99 budget", target: "≤ 100 ms", current: "62 ms" }],
  },
  {
    id: "int-8004",
    name: "Roaming partner cap — RPX",
    state: "conflict",
    owner: "b2b",
    description: "Wholesale cap on RPX roaming traffic conflicts with consumer day-pass.",
    expression: "LIMIT wholesale_throughput FOR partner=RPX <= 5Gbps",
    createdAt: isoDaysAgo(1),
    updatedAt: isoHoursAgo(3),
    conflictsWith: ["int-8001"],
  },
  {
    id: "int-8005",
    name: "VIP account preservation",
    state: "fulfilled",
    owner: "care",
    description: "Reserve preempt-priority for VIP enterprise sessions.",
    expression: "RESERVE qos_priority=1 FOR accounts IN vip_segment",
    createdAt: isoDaysAgo(120),
    updatedAt: isoDaysAgo(7),
  },
  {
    id: "int-8006",
    name: "Decommissioned legacy slice",
    state: "retired",
    owner: "noc",
    description: "Slice 4/0x000002 retired with traffic migrated to slice 1.",
    expression: "RETIRE slice (sst=4, sd=0x000002)",
    createdAt: isoDaysAgo(220),
    updatedAt: isoDaysAgo(30),
  },
];
