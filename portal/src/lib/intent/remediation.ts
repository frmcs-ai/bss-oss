import { chat, llmAvailable, llmLabel } from "@/lib/llm/client";
import type { Expectation } from "@/lib/intent/client";

/**
 * The L3 remediation advisor — the "decide → act" step the assurance
 * loop deliberately left open (closed-loop-runtime does L2: raise an
 * incident; this proposes the corrective reconfiguration). When an
 * intent degrades, it proposes grounded TS 28.541 MOI changes that
 * would move the breaching KPI back inside its target. Propose-only:
 * nothing is applied without the operator's Apply (same posture as the
 * Intent Copilot and the vital kernel).
 */

/** A breach: an expectation whose observed sample violates its target. */
export interface Breach {
  expectationId: string;
  kpi: string;
  operator: "lte" | "gte";
  target: number;
  observed: number;
  unit: string;
  scope: { sst: number; sd?: string; dnn?: string };
}

/** One proposed corrective action = a MOI attribute change (Config MnS). */
export interface RemediationAction {
  className: string; // TS 28.541 IOC to change
  id: string; // MOI id (operator confirms/edits)
  attribute: string;
  currentHint: string; // human note on the current/typical value
  proposed: unknown; // proposed attribute value (JSON)
  specRef: string;
  rationale: string;
}

export interface RemediationProposal {
  summary: string;
  actions: RemediationAction[];
  grounded: boolean;
  provider: string;
  warnings: string[];
}

/**
 * Deterministic remediation playbook — the grounded knob per KPI. The
 * LLM may propose values; these are the *mechanisms* it (and the
 * fallback) are constrained to, so a remediation is always a real,
 * spec-cited config change and never a hallucinated one.
 */
const PLAYBOOK: Record<
  string,
  (b: Breach) => Omit<RemediationAction, "rationale">
> = {
  "latency.e2e": (b) => ({
    className: "NetworkSlice",
    id: `slice-sst${b.scope.sst}`,
    attribute: "serviceProfileList[].latency",
    currentHint: `${b.observed} ${b.unit} observed vs ≤${b.target}`,
    proposed: b.target, // tighten the committed latency SLA the subnet must meet
    specRef: "TS 28.541 §6.3.3 ServiceProfile.latency",
    // Latency breach → tighten the slice ServiceProfile latency budget so
    // decomposition drives more aggressive scheduling / UPF placement.
  }),
  availability: (b) => ({
    className: "NetworkSlice",
    id: `slice-sst${b.scope.sst}`,
    attribute: "serviceProfileList[].availability",
    currentHint: `${b.observed}% observed vs ≥${b.target}%`,
    proposed: b.target,
    specRef: "TS 28.541 §6.3.3 ServiceProfile.availability",
  }),
  "throughput.dl": (b) => ({
    className: "NetworkSlice",
    id: `slice-sst${b.scope.sst}`,
    attribute: "serviceProfileList[].dLThptPerSlice.guaThpt",
    currentHint: `${b.observed} ${b.unit} observed vs ≥${b.target}`,
    proposed: Math.round(b.target * 1000), // Mbps → kbps guaranteed floor
    specRef: "TS 28.541 §6.3.3 ServiceProfile.dLThptPerSlice",
  }),
  "throughput.ul": (b) => ({
    className: "NetworkSlice",
    id: `slice-sst${b.scope.sst}`,
    attribute: "serviceProfileList[].uLThptPerSlice.guaThpt",
    currentHint: `${b.observed} ${b.unit} observed vs ≥${b.target}`,
    proposed: Math.round(b.target * 1000),
    specRef: "TS 28.541 §6.3.3 ServiceProfile.uLThptPerSlice",
  }),
  "registered.ue": (b) => ({
    className: "AMFFunction",
    id: "amf-frmcs-1",
    attribute: "weightFactor",
    currentHint: `${b.observed} UEs vs cap ${b.target} — add AMF capacity`,
    proposed: 2, // raise the AMF's load weight / add a peer in the set
    specRef: "TS 28.541 §5.3.2 AMFFunction.weightFactor",
  }),
  "reg.success": (b) => ({
    className: "AMFFunction",
    id: "amf-frmcs-1",
    attribute: "weightFactor",
    currentHint: `${b.observed}% success vs ≥${b.target}% — relieve AMF load`,
    proposed: 2,
    specRef: "TS 28.541 §5.3.2 AMFFunction.weightFactor",
  }),
};

const SYSTEM_PROMPT = `You are the assurance remediation advisor for a 5G OSS. Given breaching
TS 28.312 intent KPIs, propose corrective TS 28.541 managed-object changes that would move each
KPI back inside its target. Respond with STRICT JSON, no prose:
{ "summary": string,
  "actions": [ { "expectationId": string, "rationale": string } ] }
Rules:
- One action per breach, referencing the breach's expectationId.
- rationale: one sentence, plain language, cause → chosen mechanism.
- You choose the RATIONALE; the concrete MOI change is fixed by the OSS playbook (do not invent MOIs).
- Be faithful and minimal — never propose changes for KPIs that are within target.`;

/** Propose remediation for a set of breaches. Never applies. */
export async function proposeRemediation(
  breaches: Breach[],
  intentName: string,
): Promise<RemediationProposal> {
  const provider = llmLabel();
  const warnings: string[] = [];
  const actionable = breaches.filter((b) => PLAYBOOK[b.kpi]);
  for (const b of breaches) {
    if (!PLAYBOOK[b.kpi]) warnings.push(`no remediation playbook for KPI "${b.kpi}" — skipped`);
  }
  if (actionable.length === 0) {
    return {
      summary: "No actionable breach — nothing to remediate.",
      actions: [],
      grounded: false,
      provider,
      warnings,
    };
  }

  // Build the spec-grounded actions from the playbook (the mechanism).
  const rationaleById: Record<string, string> = {};
  let summary = `Corrective reconfiguration for "${intentName}" (${actionable.length} breach${actionable.length > 1 ? "es" : ""}).`;
  let grounded = false;

  if (await llmAvailable()) {
    try {
      const raw = await chat(
        [
          { role: "system", content: SYSTEM_PROMPT },
          {
            role: "user",
            content: JSON.stringify(
              actionable.map((b) => ({
                expectationId: b.expectationId,
                kpi: b.kpi,
                operator: b.operator,
                target: b.target,
                observed: b.observed,
                unit: b.unit,
                scope: b.scope,
              })),
            ),
          },
        ],
        { json: true, temperature: 0 },
      );
      const parsed = JSON.parse(strip(raw)) as {
        summary?: string;
        actions?: { expectationId?: string; rationale?: string }[];
      };
      if (parsed.summary) summary = parsed.summary;
      (parsed.actions ?? []).forEach((a) => {
        if (a.expectationId && a.rationale) rationaleById[a.expectationId] = a.rationale;
      });
      grounded = Object.keys(rationaleById).length > 0;
    } catch (err) {
      warnings.push(`LLM error (${(err as Error).message}) — deterministic rationale`);
    }
  } else {
    warnings.push("no LLM backend reachable — deterministic rationale (start Ollama for richer explanations)");
  }

  const actions: RemediationAction[] = actionable.map((b) => {
    const base = PLAYBOOK[b.kpi]!(b);
    const rationale =
      rationaleById[b.expectationId] ??
      defaultRationale(b, base.attribute);
    return { ...base, rationale };
  });

  return { summary, actions, grounded, provider, warnings };
}

/** Derive breaches from an intent's expectations given observed samples.
 *  Samples may come from the assessment loop; for a manual "what-if" the
 *  operator supplies them. */
export function breachesFrom(
  expectations: Expectation[],
  observed: Record<string, number>,
): Breach[] {
  const out: Breach[] = [];
  for (const e of expectations) {
    if (!e.target || e.scope === undefined) continue;
    const sample = observed[e.id];
    if (sample === undefined) continue;
    const met = e.target.operator === "lte" ? sample <= e.target.value : sample >= e.target.value;
    if (met) continue;
    out.push({
      expectationId: e.id,
      kpi: e.kpi ?? "unknown",
      operator: e.target.operator,
      target: e.target.value,
      observed: sample,
      unit: e.target.unit ?? "",
      scope: { sst: e.scope.sst, sd: e.scope.sd, dnn: e.scope.dnn },
    });
  }
  return out;
}

function defaultRationale(b: Breach, attr: string): string {
  const dir = b.operator === "lte" ? "above" : "below";
  return `${b.kpi} is ${b.observed}${b.unit} — ${dir} its ${b.target}${b.unit} target; raise ${attr} to restore the SLA.`;
}

function strip(s: string): string {
  return s
    .trim()
    .replace(/^```(?:json)?/i, "")
    .replace(/```$/, "")
    .trim();
}
