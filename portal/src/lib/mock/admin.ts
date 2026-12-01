import { isoDaysAgo, isoHoursAgo, isoMinutesAgo } from "./index";

export interface MockUser {
  id: string;
  name: string;
  email: string;
  roles: string[];
  status: "active" | "disabled";
  lastSignIn: string;
}

export const MOCK_USERS: MockUser[] = [
  { id: "u-1", name: "Operator Admin", email: "ops.admin@mmt.example", roles: ["admin"], status: "active", lastSignIn: isoMinutesAgo(5) },
  { id: "u-2", name: "Aanya Patel", email: "aanya.patel@mmt.example", roles: ["noc.engineer", "noc.operator"], status: "active", lastSignIn: isoMinutesAgo(35) },
  { id: "u-3", name: "Karim Saleh", email: "karim.saleh@mmt.example", roles: ["noc.operator"], status: "active", lastSignIn: isoHoursAgo(2) },
  { id: "u-4", name: "Emma Schultz", email: "emma.schultz@mmt.example", roles: ["care.agent"], status: "active", lastSignIn: isoHoursAgo(1) },
  { id: "u-5", name: "Tariq Aziz", email: "tariq.aziz@mmt.example", roles: ["care.supervisor"], status: "active", lastSignIn: isoHoursAgo(6) },
  { id: "u-6", name: "Hye-Jin Park", email: "hye.park@mmt.example", roles: ["billing.ops"], status: "active", lastSignIn: isoHoursAgo(4) },
  { id: "u-7", name: "Liam Murphy", email: "liam.murphy@mmt.example", roles: ["catalog.designer"], status: "active", lastSignIn: isoDaysAgo(1) },
  { id: "u-8", name: "Zara Chen", email: "zara.chen@mmt.example", roles: ["intent.designer", "ai.engineer"], status: "active", lastSignIn: isoHoursAgo(8) },
  { id: "u-9", name: "Retired SE", email: "retired@mmt.example", roles: ["noc.operator"], status: "disabled", lastSignIn: isoDaysAgo(95) },
];

export interface MockAuditEntry {
  id: string;
  ts: string;
  actor: string;
  action: string;
  target: string;
  outcome: "success" | "failure";
  detail?: string;
}

export const MOCK_AUDIT: MockAuditEntry[] = [
  { id: "a-1", ts: isoMinutesAgo(2), actor: "u-2", action: "alarm.ack", target: "alarm-a012", outcome: "success", detail: "Acknowledged ChargingOnlineLatencyHigh" },
  { id: "a-2", ts: isoMinutesAgo(6), actor: "u-2", action: "alarm.clear", target: "alarm-a008", outcome: "success" },
  { id: "a-3", ts: isoMinutesAgo(15), actor: "u-4", action: "ticket.transition", target: "tkt-5005", outcome: "success", detail: "open → resolved" },
  { id: "a-4", ts: isoMinutesAgo(45), actor: "u-7", action: "catalog.product.publish", target: "po-103", outcome: "success", detail: "Roaming Day Pass v1.2" },
  { id: "a-5", ts: isoHoursAgo(1), actor: "u-6", action: "balance.adjust", target: "bal-4", outcome: "success", detail: "+1000 credits goodwill" },
  { id: "a-6", ts: isoHoursAgo(2), actor: "u-8", action: "intent.deploy", target: "int-8003", outcome: "success" },
  { id: "a-7", ts: isoHoursAgo(3), actor: "u-3", action: "service-test.run", target: "test-1011", outcome: "success" },
  { id: "a-8", ts: isoHoursAgo(4), actor: "u-1", action: "user.role.assign", target: "u-5", outcome: "success", detail: "+care.supervisor" },
  { id: "a-9", ts: isoHoursAgo(6), actor: "u-2", action: "alarm.clear", target: "alarm-a002", outcome: "failure", detail: "MnS 502 — upstream timeout" },
  { id: "a-10", ts: isoHoursAgo(9), actor: "u-7", action: "catalog.product.retire", target: "po-090", outcome: "success" },
  { id: "a-11", ts: isoDaysAgo(1), actor: "u-8", action: "model.promote", target: "mdl-9001", outcome: "success", detail: "staging → production" },
  { id: "a-12", ts: isoDaysAgo(2), actor: "u-1", action: "tenant.config.update", target: "tenant-mvno-a", outcome: "success" },
];

export interface MockTenant {
  id: string;
  name: string;
  kind: "operator" | "mvno" | "b2b";
  subscribers: number;
  status: "active" | "onboarding" | "suspended";
}

export const MOCK_TENANTS: MockTenant[] = [
  { id: "tenant-mmt", name: "MMT Mobile (host)", kind: "operator", subscribers: 1_842_300, status: "active" },
  { id: "tenant-mvno-a", name: "Sunrise MVNO", kind: "mvno", subscribers: 245_100, status: "active" },
  { id: "tenant-mvno-b", name: "Citadel Mobile", kind: "mvno", subscribers: 92_400, status: "active" },
  { id: "tenant-b2b-iot", name: "Northwind Logistics IoT", kind: "b2b", subscribers: 18_900, status: "active" },
  { id: "tenant-mvno-c", name: "Aurora Wireless", kind: "mvno", subscribers: 0, status: "onboarding" },
];
