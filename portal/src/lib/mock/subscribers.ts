import { isoDaysAgo, isoHoursAgo } from "./index";

export interface MockSubscriber {
  id: string;
  msisdn: string;
  imsi: string;
  name: string;
  email: string;
  status: "active" | "suspended" | "barred" | "pending";
  plan: string;
  planId: string;
  accountId: string;
  createdAt: string;
  lastSeenAt: string;
  slice: { sst: string; sd: string };
  balance: { units: number; currency: string };
  consent: { marketing: boolean; analytics: boolean };
}

export const MOCK_SUBSCRIBERS: MockSubscriber[] = [
  s("sub-1001", "+15551001001", "001010000001001", "Aisha Khan", "aisha.khan@example.com", "active", "Unlimited Pro", "po-100", "acct-2001", 240, 5, 12_450, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1002", "+15551001002", "001010000001002", "Diego Ramirez", "diego.ramirez@example.com", "active", "Unlimited Pro", "po-100", "acct-2002", 30, 1, 8_900, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1003", "+15551001003", "001010000001003", "Yuki Tanaka", "yuki.tanaka@example.com", "active", "Family 5G", "po-101", "acct-2003", 180, 2, 22_300, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1004", "+15551001004", "001010000001004", "Olu Adebayo", "olu.adebayo@example.com", "suspended", "Prepaid Daily", "po-102", "acct-2004", 90, 48, 0, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1005", "+15551001005", "001010000001005", "Marie Dubois", "marie.dubois@example.com", "active", "Enterprise IoT", "po-110", "acct-2010", 365, 8, 0, "EUR", { sst: "2", sd: "0x00000a" }),
  s("sub-1006", "+15551001006", "001010000001006", "Ethan Cho", "ethan.cho@example.com", "barred", "Unlimited Pro", "po-100", "acct-2006", 730, 720, 0, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1007", "+15551001007", "001010000001007", "Priya Iyer", "priya.iyer@example.com", "active", "Family 5G", "po-101", "acct-2007", 14, 0, 14_200, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1008", "+15551001008", "001010000001008", "Mateusz Nowak", "mateusz.nowak@example.com", "pending", "Unlimited Pro", "po-100", "acct-2008", 0, 0, 0, "EUR", { sst: "1", sd: "0x000001" }),
  s("sub-1009", "+15551001009", "001010000001009", "Layla Haddad", "layla.haddad@example.com", "active", "Roaming Day Pass", "po-103", "acct-2009", 60, 4, 3_500, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1010", "+15551001010", "001010000001010", "Tomás Silva", "tomas.silva@example.com", "active", "Enterprise IoT", "po-110", "acct-2011", 450, 0, 0, "EUR", { sst: "2", sd: "0x00000a" }),
  s("sub-1011", "+15551001011", "001010000001011", "Anika Bjork", "anika.bjork@example.com", "active", "Unlimited Pro", "po-100", "acct-2012", 200, 10, 18_750, "USD", { sst: "1", sd: "0x000001" }),
  s("sub-1012", "+15551001012", "001010000001012", "Jordan Lee", "jordan.lee@example.com", "active", "Prepaid Daily", "po-102", "acct-2013", 21, 2, 750, "USD", { sst: "1", sd: "0x000001" }),
];

function s(
  id: string,
  msisdn: string,
  imsi: string,
  name: string,
  email: string,
  status: MockSubscriber["status"],
  plan: string,
  planId: string,
  accountId: string,
  daysAgo: number,
  hoursAgo: number,
  balanceUnits: number,
  currency: string,
  slice: { sst: string; sd: string },
): MockSubscriber {
  return {
    id,
    msisdn,
    imsi,
    name,
    email,
    status,
    plan,
    planId,
    accountId,
    createdAt: isoDaysAgo(daysAgo),
    lastSeenAt: isoHoursAgo(hoursAgo),
    slice,
    balance: { units: balanceUnits, currency },
    consent: { marketing: true, analytics: true },
  };
}

export function findSubscriber(idOrMsisdn: string): MockSubscriber | undefined {
  const q = idOrMsisdn.trim().toLowerCase();
  return MOCK_SUBSCRIBERS.find(
    (s) => s.id.toLowerCase() === q || s.msisdn === idOrMsisdn || s.imsi === idOrMsisdn,
  );
}

export function searchSubscribers(query: string): MockSubscriber[] {
  if (!query.trim()) return MOCK_SUBSCRIBERS;
  const q = query.toLowerCase();
  return MOCK_SUBSCRIBERS.filter(
    (s) =>
      s.name.toLowerCase().includes(q) ||
      s.email.toLowerCase().includes(q) ||
      s.id.toLowerCase().includes(q) ||
      s.msisdn.includes(q) ||
      s.imsi.includes(q),
  );
}
