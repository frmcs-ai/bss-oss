import { chat, llmAvailable, llmLabel } from "@/lib/llm/client";
import type { Expectation } from "@/lib/intent/client";

/**
 * The Intent Copilot: natural-language operator goal → a GROUNDED,
 * reviewable proposal of TS 28.312 networkKpi intentExpectations. The
 * LLM only ever *proposes* structured output; it is validated against
 * this KPI vocabulary before anything is shown, and nothing is applied
 * without the operator's explicit Apply (propose-then-apply — the same
 * posture as the vital kernel: reason where it helps, gate the action).
 */

/** Curated KPI vocabulary (TS 28.554 names + executable PromQL). The
 *  copilot maps NL goals onto these; PromQL is shown so the operator
 *  can confirm/adjust before applying — no hidden KPI→query table. */
export interface KpiDef {
  kpi: string;
  label: string;
  unit: string;
  defaultOperator: "lte" | "gte";
  /** PromQL template; {sst}/{sd}/{dnn} substituted from the scope. */
  promql: string;
  aliases: string[];
}

export const KPI_CATALOG: readonly KpiDef[] = [
  {
    kpi: "latency.e2e",
    label: "End-to-end latency",
    unit: "ms",
    defaultOperator: "lte",
    promql: 'avg(mmt_slice_latency_ms{sst="{sst}",sd="{sd}"})',
    aliases: ["latency", "delay", "rtt", "round trip"],
  },
  {
    kpi: "availability",
    label: "Slice availability",
    unit: "%",
    defaultOperator: "gte",
    promql: 'avg(mmt_slice_availability_ratio{sst="{sst}",sd="{sd}"}) * 100',
    aliases: ["availability", "uptime", "reliability", "slo"],
  },
  {
    kpi: "throughput.dl",
    label: "Downlink throughput",
    unit: "Mbps",
    defaultOperator: "gte",
    promql: 'sum(rate(mmt_upf_dl_bytes{sst="{sst}",sd="{sd}"}[5m])) * 8 / 1e6',
    aliases: ["throughput", "downlink", "bandwidth", "dl", "speed"],
  },
  {
    kpi: "throughput.ul",
    label: "Uplink throughput",
    unit: "Mbps",
    defaultOperator: "gte",
    promql: 'sum(rate(mmt_upf_ul_bytes{sst="{sst}",sd="{sd}"}[5m])) * 8 / 1e6',
    aliases: ["uplink", "ul"],
  },
  {
    kpi: "registered.ue",
    label: "Registered UEs",
    unit: "count",
    defaultOperator: "lte",
    promql: 'sum(mmt_amf_registered_ue{sst="{sst}",sd="{sd}"})',
    aliases: ["registered", "connected ues", "subscribers online", "capacity"],
  },
  {
    kpi: "reg.success",
    label: "Registration success rate",
    unit: "%",
    defaultOperator: "gte",
    promql: 'avg(mmt_amf_reg_success_ratio{sst="{sst}",sd="{sd}"}) * 100',
    aliases: ["registration success", "attach success", "access success"],
  },
];

export interface Proposal {
  intentName: string;
  expectations: Expectation[];
  rationale: string;
  grounded: boolean; // true = LLM-authored; false = deterministic fallback
  provider: string;
  warnings: string[];
}

const SYSTEM_PROMPT = `You are the Intent Copilot for a 5G BSS/OSS. Convert the operator's
natural-language goal into 3GPP TS 28.312 networkKpi intentExpectations. Respond with a
STRICT JSON object, no prose, of shape:
{
  "intentName": string,
  "rationale": string,
  "expectations": [
    { "kpi": <one of the catalog kpi ids>, "operator": "lte"|"gte", "value": number,
      "unit": string, "sst": number, "sd": string, "dnn": string }
  ]
}
Rules:
- Use ONLY these kpi ids: ${KPI_CATALOG.map((k) => k.kpi).join(", ")}.
- latency uses operator "lte"; availability/throughput/success use "gte"; registered UEs cap uses "lte".
- Default PLMN slices: SST 1 SD 000001 (mission-critical), SST 2 SD 000002, SST 3 SD 000003.
- If the goal names a slice by role (mission-critical/FRMCS → SST 1 SD 000001), use it; else SST 1 SD 000001.
- Convert units sensibly (e.g. "20 ms" → value 20 unit "ms"; "99.99%" → value 99.99 unit "%").
- Emit one expectation per distinct KPI mentioned. Keep it minimal and faithful — never invent goals.`;

/** Build a validated Expectation from catalog + scope + target. */
function buildExpectation(
  idx: number,
  kpiId: string,
  operator: "lte" | "gte",
  value: number,
  unit: string,
  sst: number,
  sd: string,
  dnn?: string,
): { exp?: Expectation; warn?: string } {
  const def = KPI_CATALOG.find((k) => k.kpi === kpiId);
  if (!def) return { warn: `unknown KPI "${kpiId}" — dropped` };
  const promql = def.promql
    .replaceAll("{sst}", String(sst))
    .replaceAll("{sd}", sd)
    .replaceAll("{dnn}", dnn ?? "");
  return {
    exp: {
      id: `exp-${idx + 1}-${def.kpi.replace(/\W/g, "")}`,
      expectationType: "networkKpi",
      scope: { sst, sd: sd || undefined, dnn: dnn || undefined },
      kpi: def.kpi,
      promql,
      target: { operator: operator ?? def.defaultOperator, value, unit: unit || def.unit },
    },
  };
}

interface LlmExp {
  kpi?: string;
  operator?: "lte" | "gte";
  value?: number;
  unit?: string;
  sst?: number;
  sd?: string;
  dnn?: string;
}

/** Propose an intent from a natural-language goal. Never applies. */
export async function propose(goal: string): Promise<Proposal> {
  const provider = llmLabel();
  const warnings: string[] = [];

  if (await llmAvailable()) {
    try {
      const raw = await chat(
        [
          { role: "system", content: SYSTEM_PROMPT },
          { role: "user", content: goal },
        ],
        { json: true, temperature: 0 },
      );
      const parsed = JSON.parse(stripFences(raw)) as {
        intentName?: string;
        rationale?: string;
        expectations?: LlmExp[];
      };
      const exps: Expectation[] = [];
      (parsed.expectations ?? []).forEach((e, i) => {
        if (!e.kpi || e.value === undefined) {
          warnings.push(`expectation ${i + 1} missing kpi/value — dropped`);
          return;
        }
        const def = KPI_CATALOG.find((k) => k.kpi === e.kpi);
        const { exp, warn } = buildExpectation(
          i,
          e.kpi,
          e.operator ?? def?.defaultOperator ?? "gte",
          e.value,
          e.unit ?? def?.unit ?? "",
          e.sst ?? 1,
          e.sd ?? "000001",
          e.dnn,
        );
        if (warn) warnings.push(warn);
        if (exp) exps.push(exp);
      });
      if (exps.length > 0) {
        return {
          intentName: parsed.intentName || summarize(goal),
          expectations: exps,
          rationale: parsed.rationale || "Derived from the operator goal.",
          grounded: true,
          provider,
          warnings,
        };
      }
      warnings.push("LLM produced no valid expectations — using deterministic fallback");
    } catch (err) {
      warnings.push(`LLM error (${(err as Error).message}) — using deterministic fallback`);
    }
  } else {
    warnings.push("no LLM backend reachable — deterministic fallback (start Ollama for NL parsing)");
  }

  return deterministic(goal, provider, warnings);
}

/** Rule-based fallback: scan the goal for known KPI aliases + numbers. */
function deterministic(goal: string, provider: string, warnings: string[]): Proposal {
  const g = goal.toLowerCase();
  const sst = /mission|frmcs|critical/.test(g) ? 1 : 1;
  const sd = "000001";
  const exps: Expectation[] = [];
  let idx = 0;
  for (const def of KPI_CATALOG) {
    const hit = def.aliases.find((a) => g.includes(a));
    if (!hit) continue;
    // Find a number near the keyword (very rough): first number with a compatible unit.
    const num = extractNumber(g, def.unit);
    if (num === null) continue;
    const { exp } = buildExpectation(idx++, def.kpi, def.defaultOperator, num, def.unit, sst, sd);
    if (exp) exps.push(exp);
  }
  if (exps.length === 0) {
    warnings.push("could not extract any KPI target from the goal — edit the proposal manually");
  }
  return {
    intentName: summarize(goal),
    expectations: exps,
    rationale: "Rule-based extraction (no LLM). Review and adjust before applying.",
    grounded: false,
    provider,
    warnings,
  };
}

function extractNumber(text: string, unit: string): number | null {
  // ms / percent / mbps-aware crude extraction.
  const patterns: RegExp[] = [];
  if (unit === "ms") patterns.push(/(\d+(?:\.\d+)?)\s*ms/, /(\d+(?:\.\d+)?)\s*millisecond/);
  if (unit === "%") patterns.push(/(\d+(?:\.\d+)?)\s*%/, /(\d+(?:\.\d+)?)\s*percent/);
  if (unit === "Mbps") patterns.push(/(\d+(?:\.\d+)?)\s*mbps/, /(\d+(?:\.\d+)?)\s*mbit/);
  if (unit === "count") patterns.push(/(\d+)\s*ues?/, /(\d+)\s*subscribers?/);
  for (const re of patterns) {
    const m = text.match(re);
    if (m) return Number(m[1]);
  }
  return null;
}

function summarize(goal: string): string {
  const s = goal.trim().replace(/\s+/g, " ");
  return s.length > 60 ? s.slice(0, 57) + "…" : s || "operator intent";
}

function stripFences(s: string): string {
  return s
    .trim()
    .replace(/^```(?:json)?/i, "")
    .replace(/```$/, "")
    .trim();
}
