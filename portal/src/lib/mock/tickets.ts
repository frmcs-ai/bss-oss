import { isoDaysAgo, isoHoursAgo } from "./index";

export type TicketState = "open" | "inProgress" | "pendingCustomer" | "resolved" | "closed";

export interface MockTicket {
  id: string;
  ref: string;
  title: string;
  state: TicketState;
  severity: "critical" | "major" | "minor" | "warning";
  category: "billing" | "service" | "device" | "fraud" | "general";
  subscriberId?: string;
  accountId: string;
  assignee?: string;
  createdAt: string;
  updatedAt: string;
  resolvedAt?: string;
  description: string;
}

export const MOCK_TICKETS: MockTicket[] = [
  t("tkt-5001", "INC-5001", "No data service in slice 1/000001", "inProgress", "major", "service", "sub-1001", "acct-2001", "NOC-L2", 36, 2, undefined, "PDU sessions failing AMBR. SMF logs show CCR-Initial rejected with grant=0."),
  t("tkt-5002", "INC-5002", "Bill amount disputed", "open", "minor", "billing", "sub-1003", "acct-2003", undefined, 8, 1, undefined, "Customer disputes Family 5G data overage charge of $14.25."),
  t("tkt-5003", "INC-5003", "SIM swap fraud suspected", "inProgress", "critical", "fraud", "sub-1006", "acct-2006", "Fraud", 4, 0.5, undefined, "Two SIM swap attempts in 2 hours from unrecognised IPs."),
  t("tkt-5004", "INC-5004", "Account barred — reactivation request", "pendingCustomer", "minor", "general", "sub-1006", "acct-2006", "Care-L1", 72, 24, undefined, "Customer paid overdue balance, requesting reactivation."),
  t("tkt-5005", "INC-5005", "Roaming charges higher than expected", "resolved", "warning", "billing", "sub-1009", "acct-2009", "Care-L2", 96, 0, isoHoursAgo(2), "Investigation: customer enabled day-pass twice. Cleared."),
  t("tkt-5006", "INC-5006", "B2B IoT pool exhausted ahead of cycle", "open", "major", "billing", undefined, "acct-2010", undefined, 6, 0.25, undefined, "Enterprise IoT pool at 102% with 4 days remaining in cycle."),
  t("tkt-5007", "INC-5007", "Slow data on uplink", "closed", "minor", "service", "sub-1012", "acct-2013", "NOC-L1", 240, 168, isoHoursAgo(168), "Resolved after gNB reconfiguration."),
  t("tkt-5008", "INC-5008", "Lost device — request bar", "resolved", "major", "device", "sub-1002", "acct-2002", "Care-L1", 18, 6, isoHoursAgo(6), "Device IMEI added to blocklist, SIM suspended pending replacement."),
];

function t(
  id: string,
  ref: string,
  title: string,
  state: TicketState,
  severity: MockTicket["severity"],
  category: MockTicket["category"],
  subscriberId: string | undefined,
  accountId: string,
  assignee: string | undefined,
  hoursAgoCreated: number,
  hoursAgoUpdated: number,
  resolvedAt: string | undefined,
  description: string,
): MockTicket {
  return {
    id,
    ref,
    title,
    state,
    severity,
    category,
    subscriberId,
    accountId,
    assignee,
    createdAt: isoHoursAgo(hoursAgoCreated),
    updatedAt: isoHoursAgo(hoursAgoUpdated),
    resolvedAt,
    description,
  };
}

// Helper so personas can sort by recency.
export function recentTickets(limit = 10) {
  return [...MOCK_TICKETS]
    .sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
    .slice(0, limit);
}

// Unused dependency to keep tree-shake honest — referenced by audit page later.
export const TICKETS_BY_SUBSCRIBER = (subscriberId: string) =>
  MOCK_TICKETS.filter((t) => t.subscriberId === subscriberId);

void isoDaysAgo;
