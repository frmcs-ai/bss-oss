import { z } from "zod";

/**
 * Server-side env. Read once at import time; throws if anything
 * required is missing in non-dev.
 */
const Schema = z.object({
  NODE_ENV: z.enum(["development", "production", "test"]).default("production"),
  AUTH_SECRET: z.string().min(32, "AUTH_SECRET must be at least 32 chars").optional(),
  AUTH_KEYCLOAK_ID: z.string().optional(),
  AUTH_KEYCLOAK_SECRET: z.string().optional(),
  AUTH_KEYCLOAK_ISSUER: z.string().url().optional(),
  PROMETHEUS_URL: z.string().url().default("http://prometheus-operated.observability.svc.cluster.local:9090"),
  MNS_NORTHBOUND_URL: z
    .string()
    .url()
    .default("http://mns-northbound.bss-oss.svc.cluster.local:8080"),
  NFVO_ADAPTER_URL: z
    .string()
    .url()
    .default("http://nfvo-adapter.bss-oss.svc.cluster.local:8080"),
  PROVISIONING_GATEWAY_URL: z
    .string()
    .url()
    .default("http://provisioning-gateway.bss-oss.svc.cluster.local:8080"),
  INTENT_OSS_URL: z
    .string()
    .url()
    .default("http://intent-oss.bss-oss.svc.cluster.local:8080"),
  // UPF probe/readout port — the live PDU-session / PFCP-rule viewer.
  UPF_URL: z.string().url().default("http://upf.mmt-5gc.svc.cluster.local:8081"),
  // eSIM-lite SIM-provisioning — SIM-side personalization (routing
  // indicator + SUCI calc info + USIM blob), separate from the UDR.
  SIM_PROVISIONING_URL: z
    .string()
    .url()
    .default("http://sim-provisioning.bss-oss.svc.cluster.local:8080"),
  // SwLCM — immutable release authority and domain deployment orchestration.
  SWLCM_URL: z.string().url(),
  SWLCM_API_TOKEN_FILE: z.string().min(1),
  // obs-ai — the lean OpenTelemetry backend: OTLP trace ingest + query +
  // deterministic RCA grounding for the Observability page + AI RCA copilot.
  OBS_AI_URL: z
    .string()
    .url()
    .default("http://obs-ai.bss-oss.svc.cluster.local:8080"),
  // LLM backend for the Intent Copilot. Default is a LOCAL model
  // (Ollama) — no key, works offline. Others via OpenAI-compatible API.
  PORTAL_LLM: z.string().optional(), // "0" force-disables
  PORTAL_LLM_PROVIDER: z.string().optional(),
  PORTAL_LLM_MODEL: z.string().optional(),
  PORTAL_LLM_BASE_URL: z.string().optional(),
  PORTAL_LLM_API_KEY: z.string().optional(),
  // Monolithic 5G core's web/config API (Infrastructure page — the
  // socket↔pmd UPF-mode toggle for the A/B scenarios). Optional: the
  // monolithic core is a separate VM, absent in stateless-only benches.
  CORE_CONFIG_URL: z.string().url().optional(),
  TMF_EVENT_MGMT_URL: z.string().url().optional(),
  TMF_INCIDENT_MGMT_URL: z.string().url().optional(),
  TMF_TROUBLE_TICKET_URL: z.string().url().optional(),
  TMF_SERVICE_PROBLEM_URL: z.string().url().optional(),
  TMF_SERVICE_TEST_URL: z.string().url().optional(),
});

const parsed = Schema.safeParse(process.env);
// Server-only validation. Client components import `publicEnv` from this same
// module, which pulls the whole file into the browser bundle where the
// server-only vars (SWLCM_URL, SWLCM_API_TOKEN_FILE, …) are never present. We
// must therefore only hard-fail on the server; on the client this never runs.
const isServer = typeof window === "undefined";
if (isServer && !parsed.success && process.env.NODE_ENV === "production") {
  // In prod we hard-fail. In dev we warn — devs may want to spin
  // up just one piece at a time.
  // eslint-disable-next-line no-console
  console.error("Invalid env:", parsed.error.flatten().fieldErrors);
  throw new Error("Invalid server environment");
}

// Never `Schema.parse({})` on the fallback — that re-throws on the required
// fields (the exact crash on the client). Only the server reads `env`'s
// server-only URLs; the client just needs `publicEnv` not to throw.
export const env = (parsed.success ? parsed.data : process.env) as z.infer<typeof Schema>;

/** Public env exposed to the browser. */
export const publicEnv = {
  appName: process.env.NEXT_PUBLIC_APP_NAME ?? "MMT Studio BSS/OSS",
  defaultLocale: process.env.NEXT_PUBLIC_DEFAULT_LOCALE ?? "en",
  supportedLocales: (process.env.NEXT_PUBLIC_SUPPORTED_LOCALES ?? "en,ar").split(","),
  grafanaOrigin: process.env.NEXT_PUBLIC_GRAFANA_ORIGIN ?? "",
  dashboards: {
    bss: process.env.NEXT_PUBLIC_GRAFANA_DASHBOARD_BSS ?? "mmt-bss-overview",
    slice: process.env.NEXT_PUBLIC_GRAFANA_DASHBOARD_SLICE ?? "mmt-slice-overview",
    mns: process.env.NEXT_PUBLIC_GRAFANA_DASHBOARD_MNS ?? "mmt-mns-overview",
  },
} as const;
