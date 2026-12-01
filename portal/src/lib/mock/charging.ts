import { isoHoursAgo, isoMinutesAgo } from "./index";

export interface MockCDR {
  id: string;
  recordType: "online" | "offline";
  subscriberId: string;
  msisdn: string;
  slice: { sst: string; sd: string };
  startTime: string;
  duration: number;       // seconds
  bytesUplink: number;
  bytesDownlink: number;
  ratingGroup: number;
  chargingId: string;
  ratedAmount: number;
  currency: string;
  result: "ok" | "creditLimitReached" | "rejected";
}

export interface MockBalance {
  id: string;
  accountId: string;
  subscriberId?: string;
  bucket: "data" | "voice" | "sms" | "credit";
  units: number;
  unitLabel: string;
  currency?: string;
  validityEnd: string;
  policyId: string;
}

export const MOCK_CDRS: MockCDR[] = Array.from({ length: 36 }, (_, i) => {
  const online = i % 3 !== 0;
  const sub = i % 10;
  return {
    id: `cdr-7${(2000 + i).toString()}`,
    recordType: online ? "online" : "offline",
    subscriberId: `sub-10${(0 + sub).toString().padStart(2, "0")}`,
    msisdn: `+1555100100${sub}`,
    slice: { sst: i % 5 === 0 ? "2" : "1", sd: i % 5 === 0 ? "0x00000a" : "0x000001" },
    startTime: isoMinutesAgo(i * 7),
    duration: 60 + (i % 10) * 30,
    bytesUplink: 50_000 + i * 12_345,
    bytesDownlink: 200_000 + i * 78_912,
    ratingGroup: 10 + (i % 4),
    chargingId: `chg-${100 + i}`,
    ratedAmount: Math.round((0.001 + i * 0.0005) * 10000) / 10000,
    currency: "USD",
    result: i % 13 === 0 ? "creditLimitReached" : i % 17 === 0 ? "rejected" : "ok",
  };
});

export const MOCK_BALANCES: MockBalance[] = [
  { id: "bal-1", accountId: "acct-2001", subscriberId: "sub-1001", bucket: "data", units: 12_450_000_000, unitLabel: "bytes", validityEnd: isoHoursAgo(-48), policyId: "cp-postpaid-flat" },
  { id: "bal-2", accountId: "acct-2002", subscriberId: "sub-1002", bucket: "data", units: 8_900_000_000, unitLabel: "bytes", validityEnd: isoHoursAgo(-72), policyId: "cp-postpaid-flat" },
  { id: "bal-3", accountId: "acct-2003", subscriberId: "sub-1003", bucket: "data", units: 22_300_000_000, unitLabel: "bytes", validityEnd: isoHoursAgo(-200), policyId: "cp-postpaid-pool" },
  { id: "bal-4", accountId: "acct-2009", subscriberId: "sub-1009", bucket: "credit", units: 3_500, unitLabel: "credits", currency: "USD", validityEnd: isoHoursAgo(-12), policyId: "cp-prepaid-roaming" },
  { id: "bal-5", accountId: "acct-2013", subscriberId: "sub-1012", bucket: "credit", units: 750, unitLabel: "credits", currency: "USD", validityEnd: isoHoursAgo(-24), policyId: "cp-prepaid-daily" },
];

export interface MockBillCycle {
  id: string;
  cycleStart: string;
  cycleEnd: string;
  accountsBilled: number;
  accountsPending: number;
  accountsFailed: number;
  total: number;
  state: "open" | "rating" | "billing" | "closed";
}

export const MOCK_BILL_CYCLES: MockBillCycle[] = [
  { id: "bc-2026-05", cycleStart: "2026-05-01", cycleEnd: "2026-05-31", accountsBilled: 18_320, accountsPending: 124, accountsFailed: 3, total: 1_842_300, state: "billing" },
  { id: "bc-2026-04", cycleStart: "2026-04-01", cycleEnd: "2026-04-30", accountsBilled: 18_104, accountsPending: 0, accountsFailed: 7, total: 1_810_750, state: "closed" },
  { id: "bc-2026-03", cycleStart: "2026-03-01", cycleEnd: "2026-03-31", accountsBilled: 17_960, accountsPending: 0, accountsFailed: 2, total: 1_771_200, state: "closed" },
];
