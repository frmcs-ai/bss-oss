export interface MockProduct {
  id: string;
  name: string;
  family: "consumer" | "family" | "prepaid" | "iot" | "roaming";
  status: "active" | "retired" | "draft";
  price: { recurring: number; currency: string; period: "month" | "day" | "year" };
  description: string;
  serviceSpecIds: string[];
  chargingPolicyId: string;
  validFrom: string;
  validTo?: string;
}

export interface MockServiceSpec {
  id: string;
  name: string;
  category: "mbb" | "voice" | "sms" | "iot" | "v2x";
  ambrDownlink: string;
  ambrUplink: string;
  dnn: string;
  slice: { sst: string; sd: string };
  qi: number;
}

export interface MockResourceSpec {
  id: string;
  name: string;
  category: "sim" | "esim" | "device" | "cpe";
  vendor: string;
  status: "active" | "retired";
}

export interface MockSliceTemplate {
  id: string;
  name: string;
  sst: string;
  sd: string;
  description: string;
  ambr: { dl: string; ul: string };
  defaultDnns: string[];
  defaultQi: number;
}

export interface MockChargingPolicy {
  id: string;
  name: string;
  mode: "online-prepaid" | "offline-postpaid" | "hybrid";
  grantSize: number; // units
  grantUnitLabel: string;
  validity: number; // seconds
  ratesPerUnit: number;
  ratesCurrency: string;
}

export const MOCK_PRODUCTS: MockProduct[] = [
  { id: "po-100", name: "Unlimited Pro", family: "consumer", status: "active", price: { recurring: 70, currency: "USD", period: "month" }, description: "5G unlimited data + voice + SMS, with international fair-use.", serviceSpecIds: ["svc-mbb-1", "svc-voice-1", "svc-sms-1"], chargingPolicyId: "cp-postpaid-flat", validFrom: "2024-01-01" },
  { id: "po-101", name: "Family 5G", family: "family", status: "active", price: { recurring: 120, currency: "USD", period: "month" }, description: "Family plan, 4 lines pooled, parental controls.", serviceSpecIds: ["svc-mbb-1", "svc-voice-1", "svc-sms-1"], chargingPolicyId: "cp-postpaid-pool", validFrom: "2024-01-01" },
  { id: "po-102", name: "Prepaid Daily", family: "prepaid", status: "active", price: { recurring: 2, currency: "USD", period: "day" }, description: "Pay-as-you-go data, 24h validity.", serviceSpecIds: ["svc-mbb-2"], chargingPolicyId: "cp-prepaid-daily", validFrom: "2024-01-01" },
  { id: "po-103", name: "Roaming Day Pass", family: "roaming", status: "active", price: { recurring: 10, currency: "USD", period: "day" }, description: "Roaming data + voice for 24h.", serviceSpecIds: ["svc-mbb-roam"], chargingPolicyId: "cp-prepaid-roaming", validFrom: "2024-03-01" },
  { id: "po-110", name: "Enterprise IoT", family: "iot", status: "active", price: { recurring: 2, currency: "EUR", period: "month" }, description: "Per-SIM IoT plan with shared 1 TB pool.", serviceSpecIds: ["svc-iot-1"], chargingPolicyId: "cp-iot-pool", validFrom: "2024-01-01" },
  { id: "po-090", name: "Legacy LTE Pro", family: "consumer", status: "retired", price: { recurring: 60, currency: "USD", period: "month" }, description: "Retired in favour of Unlimited Pro.", serviceSpecIds: ["svc-mbb-legacy"], chargingPolicyId: "cp-postpaid-flat", validFrom: "2020-01-01", validTo: "2024-12-31" },
];

export const MOCK_SERVICE_SPECS: MockServiceSpec[] = [
  { id: "svc-mbb-1", name: "5G MBB — Consumer", category: "mbb", ambrDownlink: "1 Gbps", ambrUplink: "200 Mbps", dnn: "internet", slice: { sst: "1", sd: "0x000001" }, qi: 9 },
  { id: "svc-mbb-2", name: "5G MBB — Prepaid", category: "mbb", ambrDownlink: "200 Mbps", ambrUplink: "50 Mbps", dnn: "internet", slice: { sst: "1", sd: "0x000001" }, qi: 9 },
  { id: "svc-mbb-roam", name: "5G MBB — Roaming", category: "mbb", ambrDownlink: "500 Mbps", ambrUplink: "100 Mbps", dnn: "internet", slice: { sst: "1", sd: "0x000001" }, qi: 8 },
  { id: "svc-voice-1", name: "5G VoNR — Consumer", category: "voice", ambrDownlink: "—", ambrUplink: "—", dnn: "ims", slice: { sst: "1", sd: "0x000001" }, qi: 1 },
  { id: "svc-sms-1", name: "SMS over NAS", category: "sms", ambrDownlink: "—", ambrUplink: "—", dnn: "—", slice: { sst: "1", sd: "0x000001" }, qi: 5 },
  { id: "svc-iot-1", name: "NB-IoT — Enterprise", category: "iot", ambrDownlink: "1 Mbps", ambrUplink: "500 kbps", dnn: "iot", slice: { sst: "2", sd: "0x00000a" }, qi: 80 },
  { id: "svc-mbb-legacy", name: "LTE MBB — Legacy", category: "mbb", ambrDownlink: "150 Mbps", ambrUplink: "50 Mbps", dnn: "internet", slice: { sst: "1", sd: "0x000001" }, qi: 9 },
];

export const MOCK_RESOURCE_SPECS: MockResourceSpec[] = [
  { id: "res-sim-1", name: "SIM — 3FF Triple-cut", category: "sim", vendor: "Gemalto", status: "active" },
  { id: "res-esim-1", name: "eSIM — Consumer", category: "esim", vendor: "Idemia", status: "active" },
  { id: "res-cpe-1", name: "Indoor 5G CPE", category: "cpe", vendor: "Nokia FastMile", status: "active" },
  { id: "res-device-1", name: "Reference smartphone", category: "device", vendor: "Various", status: "active" },
];

export const MOCK_SLICE_TEMPLATES: MockSliceTemplate[] = [
  { id: "slt-1", name: "eMBB — Consumer", sst: "1", sd: "0x000001", description: "Default consumer broadband slice.", ambr: { dl: "1 Gbps", ul: "200 Mbps" }, defaultDnns: ["internet", "ims"], defaultQi: 9 },
  { id: "slt-2", name: "IoT — Enterprise", sst: "2", sd: "0x00000a", description: "Massive-IoT slice for enterprise meters.", ambr: { dl: "1 Mbps", ul: "500 kbps" }, defaultDnns: ["iot"], defaultQi: 80 },
  { id: "slt-3", name: "URLLC — V2X", sst: "3", sd: "0x000064", description: "Ultra-reliable low-latency for vehicular.", ambr: { dl: "100 Mbps", ul: "100 Mbps" }, defaultDnns: ["v2x"], defaultQi: 82 },
];

export const MOCK_CHARGING_POLICIES: MockChargingPolicy[] = [
  { id: "cp-postpaid-flat", name: "Postpaid Flat", mode: "offline-postpaid", grantSize: 0, grantUnitLabel: "—", validity: 0, ratesPerUnit: 0, ratesCurrency: "USD" },
  { id: "cp-postpaid-pool", name: "Postpaid Pool", mode: "offline-postpaid", grantSize: 0, grantUnitLabel: "—", validity: 0, ratesPerUnit: 0, ratesCurrency: "USD" },
  { id: "cp-prepaid-daily", name: "Prepaid Daily", mode: "online-prepaid", grantSize: 1_073_741_824, grantUnitLabel: "bytes", validity: 86_400, ratesPerUnit: 0.000_000_002, ratesCurrency: "USD" },
  { id: "cp-prepaid-roaming", name: "Prepaid Roaming", mode: "online-prepaid", grantSize: 536_870_912, grantUnitLabel: "bytes", validity: 86_400, ratesPerUnit: 0.000_000_018, ratesCurrency: "USD" },
  { id: "cp-iot-pool", name: "IoT Pool — 1TB", mode: "hybrid", grantSize: 5_242_880, grantUnitLabel: "bytes", validity: 3_600, ratesPerUnit: 0.000_000_001, ratesCurrency: "EUR" },
];
