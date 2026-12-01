import { isoDaysAgo } from "./index";

export interface MockBillLine {
  id: string;
  category: "voice" | "data" | "sms" | "roaming" | "subscription" | "device" | "adjustment";
  description: string;
  units?: number;
  unitLabel?: string;
  amount: number;
}

export interface MockBill {
  id: string;
  accountId: string;
  subscriberId?: string;
  state: "due" | "paid" | "overdue" | "voided";
  cycleStart: string;
  cycleEnd: string;
  dueDate: string;
  currency: string;
  totalAmount: number;
  paidAmount: number;
  lines: MockBillLine[];
}

export const MOCK_BILLS: MockBill[] = [
  b("bill-4001", "acct-2001", "sub-1001", "due", 30, 0, 14, 89.5, 0, "USD", [
    { id: "l1", category: "subscription", description: "Unlimited Pro — monthly", amount: 70.0 },
    { id: "l2", category: "roaming", description: "Roaming day pass × 2", units: 2, unitLabel: "passes", amount: 19.5 },
  ]),
  b("bill-4002", "acct-2003", "sub-1003", "paid", 30, 0, 14, 134.25, 134.25, "USD", [
    { id: "l3", category: "subscription", description: "Family 5G — monthly", amount: 120.0 },
    { id: "l4", category: "data", description: "Overage data (4.5 GB)", units: 4.5, unitLabel: "GB", amount: 14.25 },
  ]),
  b("bill-4003", "acct-2006", "sub-1006", "overdue", 60, 30, -16, 240.0, 80.0, "USD", [
    { id: "l5", category: "subscription", description: "Unlimited Pro × 2 months", amount: 140.0 },
    { id: "l6", category: "device", description: "Device instalment (4/24)", amount: 100.0 },
  ]),
  b("bill-4004", "acct-2010", undefined, "paid", 30, 0, 14, 2_450.0, 2_450.0, "EUR", [
    { id: "l7", category: "subscription", description: "Enterprise IoT — 1,200 SIMs", amount: 2_400.0 },
    { id: "l8", category: "data", description: "Pooled data overage", units: 25, unitLabel: "GB", amount: 50.0 },
  ]),
  b("bill-4005", "acct-2007", "sub-1007", "due", 30, 0, 7, 102.5, 0, "USD", [
    { id: "l9", category: "subscription", description: "Family 5G — monthly", amount: 100.0 },
    { id: "l10", category: "sms", description: "SMS overage", units: 50, unitLabel: "msgs", amount: 2.5 },
  ]),
];

function b(
  id: string,
  accountId: string,
  subscriberId: string | undefined,
  state: MockBill["state"],
  startDays: number,
  endDays: number,
  dueOffsetDays: number,
  total: number,
  paid: number,
  currency: string,
  lines: MockBillLine[],
): MockBill {
  return {
    id,
    accountId,
    subscriberId,
    state,
    cycleStart: isoDaysAgo(startDays),
    cycleEnd: isoDaysAgo(endDays),
    dueDate: isoDaysAgo(-dueOffsetDays),
    currency,
    totalAmount: total,
    paidAmount: paid,
    lines,
  };
}
