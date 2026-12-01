import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { chat, llmAvailable, llmLabel } from "@/lib/llm/client";
import { analyzeTrace, getServiceMap, type Analysis, type ServiceMap } from "@/lib/obs/client";

export const dynamic = "force-dynamic";

interface RcaBody {
  traceId: string;
  question?: string;
}

/**
 * AI root-cause copilot. It grounds strictly on obs-ai's deterministic trace
 * analysis (critical path, slowest span, error spans) plus the service map,
 * then asks the LLM to narrate the most likely cause + next action. The
 * grounding is always returned and rendered; the LLM narrative is additive and
 * degrades gracefully (empty when no model is reachable — Ollama by default).
 * The AI narrates real evidence, it does not invent spans.
 */
export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  const body = (await req.json()) as RcaBody;
  if (!body.traceId) return NextResponse.json({ error: "traceId is required" }, { status: 400 });

  let analysis: Analysis;
  let svcMap: ServiceMap;
  try {
    [analysis, svcMap] = await Promise.all([analyzeTrace(body.traceId), getServiceMap()]);
  } catch (err) {
    return NextResponse.json({ error: "obs-ai: " + (err as Error).message }, { status: 502 });
  }

  const grounding = buildGrounding(analysis, svcMap);
  const available = await llmAvailable();
  let narrative = "";
  let usedLlm = false;

  if (available) {
    try {
      narrative = await chat(
        [
          {
            role: "system",
            content:
              "You are an SRE root-cause assistant for a 5G BSS/OSS estate instrumented with OpenTelemetry. " +
              "You are given the deterministic analysis of ONE distributed trace (critical path, slowest span, " +
              "error spans) and the service map. In 3–5 sentences, state the most likely root cause and one " +
              "concrete next action. Ground every claim in the evidence provided; never invent spans, services, " +
              "or numbers. If the trace has no error and low latency, say it looks healthy.",
          },
          {
            role: "user",
            content:
              (body.question?.trim() ? `Operator question: ${body.question.trim()}\n\n` : "") +
              "Trace evidence (JSON):\n" +
              JSON.stringify(grounding),
          },
        ],
        // Keep it tight: a 3–5 sentence narrative, sized so a local CPU model
        // (Ollama default) answers well inside the client timeout.
        { temperature: 0.1, maxTokens: 220 },
      );
      usedLlm = true;
    } catch {
      narrative = ""; // degrade to deterministic grounding only
    }
  }

  await audit({
    actor: session.user?.email ?? "operator",
    action: "observability.rca",
    target: body.traceId,
    outcome: "success",
    detail: { usedLlm, hasError: analysis.errorCount > 0 },
  });

  return NextResponse.json({
    analysis,
    narrative,
    llm: { available, used: usedLlm, label: llmLabel() },
  });
}

// buildGrounding trims the analysis + service map to the salient facts so the
// prompt stays small and every token is evidence.
function buildGrounding(a: Analysis, sm: ServiceMap) {
  return {
    root: { service: a.rootService, operation: a.rootName },
    durationMs: a.durationMs,
    spanCount: a.spanCount,
    services: a.services,
    errorCount: a.errorCount,
    deterministicSummary: a.summary,
    criticalPath: a.criticalPath.map((s) => ({
      service: s.service,
      op: s.name,
      durationMs: s.durationMs,
      selfMs: s.selfMs,
      error: s.error,
    })),
    slowestSpan: a.slowest
      ? { service: a.slowest.service, op: a.slowest.name, selfMs: a.slowest.selfMs }
      : null,
    errorSpans: (a.errors ?? []).map((s) => ({
      service: s.service,
      op: s.name,
      message: s.statusMessage,
    })),
    serviceHealth: sm.services
      .filter((s) => a.services.includes(s.service))
      .map((s) => ({ service: s.service, p95Ms: s.p95Ms, errorRatePct: s.errorRate })),
  };
}
