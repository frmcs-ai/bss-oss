import { isoDaysAgo, isoHoursAgo } from "./index";

export type ModelStage = "experimentation" | "staging" | "production" | "retired";

export interface MockModel {
  id: string;
  name: string;
  family: "anomaly-detection" | "traffic-forecast" | "rca" | "churn" | "fraud" | "intent-translation";
  stage: ModelStage;
  version: string;
  framework: "pytorch" | "sklearn" | "xgboost" | "tensorflow" | "onnx";
  owner: string;
  registeredAt: string;
  lastEvaluatedAt: string;
  drift: { status: "ok" | "warn" | "alert"; psi: number };
  ig1251: { problem: string; data: string; risk: string };
}

export const MOCK_MODELS: MockModel[] = [
  m("mdl-9001", "kpi-anomaly-detector", "anomaly-detection", "production", "v2.3.1", "pytorch", "obs-team", 90, 2, "ok", 0.08, "Detect anomalous KPI drops per slice and per NF.", "TS 28.552 measurements + NF metrics", "False positives -> alert fatigue; mitigated with stricter PSI thresholds."),
  m("mdl-9002", "traffic-forecast-7d", "traffic-forecast", "production", "v1.4.0", "xgboost", "capacity-team", 60, 24, "warn", 0.21, "7-day per-cell traffic forecast for capacity planning.", "Per-cell PRB usage + holidays", "Drift expected during retail-event seasonality — to be retrained quarterly."),
  m("mdl-9003", "rca-alarm-correlator", "rca", "staging", "v0.9.0-rc2", "sklearn", "obs-team", 21, 6, "ok", 0.05, "Root-cause hypotheses for incident clusters.", "TS 28.545 alarms + topology + Holmes ref data", "Hypotheses are advisory only — operator confirms before action."),
  m("mdl-9004", "churn-30d", "churn", "production", "v3.1.0", "xgboost", "growth-team", 180, 48, "ok", 0.10, "30-day churn risk per subscriber.", "BSS billing + usage + ticket history", "Sensitive attributes excluded per GDPR DPIA-2025-04."),
  m("mdl-9005", "fraud-sim-swap", "fraud", "production", "v2.0.4", "pytorch", "fraud-team", 250, 1, "alert", 0.34, "SIM swap fraud risk score.", "Auth events + device fingerprint + ticket history", "PSI alert triggered — schedule retraining; explicit hold on auto-actions."),
  m("mdl-9006", "intent-translation-llm", "intent-translation", "experimentation", "v0.3.2", "onnx", "ai-platform", 7, 0.5, "warn", 0.18, "LLM that translates natural-language intent into TMF921 expressions.", "Curated intent corpus; no PII.", "Hallucination risk — outputs go to designer review, never autodeployed."),
];

function m(
  id: string,
  name: string,
  family: MockModel["family"],
  stage: ModelStage,
  version: string,
  framework: MockModel["framework"],
  owner: string,
  daysAgoReg: number,
  hoursAgoEval: number,
  driftStatus: MockModel["drift"]["status"],
  psi: number,
  problem: string,
  data: string,
  risk: string,
): MockModel {
  return {
    id,
    name,
    family,
    stage,
    version,
    framework,
    owner,
    registeredAt: isoDaysAgo(daysAgoReg),
    lastEvaluatedAt: isoHoursAgo(hoursAgoEval),
    drift: { status: driftStatus, psi },
    ig1251: { problem, data, risk },
  };
}

export interface MockTrainingJob {
  id: string;
  modelId: string;
  state: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  startedAt: string;
  finishedAt?: string;
  metrics?: Record<string, number>;
}

export const MOCK_TRAINING_JOBS: MockTrainingJob[] = [
  { id: "trn-1", modelId: "mdl-9005", state: "running", startedAt: isoHoursAgo(2), metrics: { auc: 0.91, "loss": 0.084 } },
  { id: "trn-2", modelId: "mdl-9001", state: "succeeded", startedAt: isoDaysAgo(2), finishedAt: isoDaysAgo(2), metrics: { f1: 0.78, recall: 0.82 } },
  { id: "trn-3", modelId: "mdl-9003", state: "queued", startedAt: isoHoursAgo(0.1) },
  { id: "trn-4", modelId: "mdl-9002", state: "failed", startedAt: isoHoursAgo(6), finishedAt: isoHoursAgo(4) },
];

export interface MockInferenceEndpoint {
  id: string;
  modelId: string;
  url: string;
  qps: number;
  p99ms: number;
  cpu: number;
  state: "online" | "degraded" | "offline";
}

export const MOCK_INFERENCE: MockInferenceEndpoint[] = [
  { id: "inf-1", modelId: "mdl-9001", url: "https://infer.bss-oss.local/anomaly", qps: 42, p99ms: 18, cpu: 0.34, state: "online" },
  { id: "inf-2", modelId: "mdl-9004", url: "https://infer.bss-oss.local/churn",   qps: 8,  p99ms: 110, cpu: 0.21, state: "online" },
  { id: "inf-3", modelId: "mdl-9005", url: "https://infer.bss-oss.local/fraud",   qps: 120, p99ms: 64, cpu: 0.72, state: "degraded" },
];
