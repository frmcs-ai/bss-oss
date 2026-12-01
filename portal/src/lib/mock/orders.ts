import { isoHoursAgo } from "./index";

export type OrderState =
  | "acknowledged"
  | "inProgress"
  | "pending"
  | "completed"
  | "failed"
  | "cancelled";

export interface MockOrderItem {
  id: string;
  action: "add" | "modify" | "delete";
  productOffering: { id: string; name: string };
  state: OrderState;
}

export interface MockOrder {
  id: string;
  state: OrderState;
  category: "new-line" | "device-swap" | "plan-change" | "suspend" | "iot-bulk";
  description: string;
  orderDate: string;
  expectedCompletionDate?: string;
  completionDate?: string;
  subscriberId?: string;
  accountId: string;
  channel: "self-service" | "retail" | "care" | "b2b-api";
  items: MockOrderItem[];
  note?: string;
}

export const MOCK_ORDERS: MockOrder[] = [
  o("ord-3001", "inProgress", "new-line", "Activate new SIM", 2, "sub-1011", "acct-2012", "self-service", [{ id: "oi-1", action: "add", productOffering: { id: "po-100", name: "Unlimited Pro" }, state: "inProgress" }]),
  o("ord-3002", "completed", "plan-change", "Upgrade to Family 5G", 6, "sub-1003", "acct-2003", "care", [{ id: "oi-2", action: "modify", productOffering: { id: "po-101", name: "Family 5G" }, state: "completed" }]),
  o("ord-3003", "acknowledged", "iot-bulk", "Provision 50 IoT devices", 1, undefined, "acct-2010", "b2b-api", [{ id: "oi-3", action: "add", productOffering: { id: "po-110", name: "Enterprise IoT" }, state: "acknowledged" }]),
  o("ord-3004", "failed", "device-swap", "eSIM swap (UDR write failed)", 3, "sub-1006", "acct-2006", "retail", [{ id: "oi-4", action: "modify", productOffering: { id: "po-100", name: "Unlimited Pro" }, state: "failed" }]),
  o("ord-3005", "pending", "suspend", "Customer-initiated suspend", 0.5, "sub-1004", "acct-2004", "self-service", [{ id: "oi-5", action: "modify", productOffering: { id: "po-102", name: "Prepaid Daily" }, state: "pending" }]),
  o("ord-3006", "inProgress", "new-line", "Port-in from MNO-X", 4, undefined, "acct-2008", "retail", [{ id: "oi-6", action: "add", productOffering: { id: "po-100", name: "Unlimited Pro" }, state: "inProgress" }]),
  o("ord-3007", "completed", "plan-change", "Downgrade to Prepaid", 30, "sub-1012", "acct-2013", "self-service", [{ id: "oi-7", action: "modify", productOffering: { id: "po-102", name: "Prepaid Daily" }, state: "completed" }]),
  o("ord-3008", "cancelled", "new-line", "Cancelled by customer", 12, undefined, "acct-2014", "self-service", [{ id: "oi-8", action: "add", productOffering: { id: "po-101", name: "Family 5G" }, state: "cancelled" }]),
  o("ord-3009", "inProgress", "iot-bulk", "Add 1200 NB-IoT meters", 22, undefined, "acct-2011", "b2b-api", [{ id: "oi-9", action: "add", productOffering: { id: "po-110", name: "Enterprise IoT" }, state: "inProgress" }]),
  o("ord-3010", "acknowledged", "plan-change", "Add roaming pass", 0.25, "sub-1009", "acct-2009", "care", [{ id: "oi-10", action: "add", productOffering: { id: "po-103", name: "Roaming Day Pass" }, state: "acknowledged" }]),
];

function o(
  id: string,
  state: OrderState,
  category: MockOrder["category"],
  description: string,
  hoursAgo: number,
  subscriberId: string | undefined,
  accountId: string,
  channel: MockOrder["channel"],
  items: MockOrderItem[],
): MockOrder {
  return {
    id,
    state,
    category,
    description,
    orderDate: isoHoursAgo(hoursAgo),
    expectedCompletionDate: state === "completed" || state === "cancelled" ? undefined : isoHoursAgo(-1),
    completionDate: state === "completed" ? isoHoursAgo(hoursAgo - 1) : undefined,
    subscriberId,
    accountId,
    channel,
    items,
  };
}
