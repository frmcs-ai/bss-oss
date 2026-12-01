import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { hasAnyRole } from "@/lib/rbac";
import { listIntents } from "@/lib/intent/client";
import { breachesFrom, proposeRemediation } from "@/lib/intent/remediation";

export const dynamic = "force-dynamic";

/**
 * L3 remediation advisor: given a (degraded) intent and observed KPI
 * samples, propose grounded TS 28.541 corrective changes. Propose-only
 * — no side effects; applying goes through the Config MnS path
 * (/api/config/nrm) after the operator reviews the diff.
 *
 * Body: { intentId, observed: { <expectationId>: sample } }
 * `observed` comes from the assessment loop; for a manual "what-if" the
 * operator supplies the breaching samples.
 */
export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, ["admin", "noc.engineer"])) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  let body: { intentId?: string; observed?: Record<string, number> };
  try {
    body = (await req.json()) as typeof body;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  if (!body.intentId || !body.observed) {
    return NextResponse.json({ error: "intentId and observed{} required" }, { status: 400 });
  }

  let intent;
  try {
    const intents = await listIntents();
    intent = intents.find((i) => i.id === body.intentId);
  } catch (err) {
    return NextResponse.json({ error: `intent-oss unreachable: ${(err as Error).message}` }, { status: 502 });
  }
  if (!intent) return NextResponse.json({ error: "intent not found" }, { status: 404 });

  const breaches = breachesFrom(intent.intentExpectation, body.observed);
  if (breaches.length === 0) {
    return NextResponse.json({
      proposal: {
        summary: "All expectations within target — no remediation needed.",
        actions: [],
        grounded: false,
        provider: "",
        warnings: [],
      },
      breaches: [],
    });
  }

  const proposal = await proposeRemediation(breaches, intent.name ?? intent.id);
  return NextResponse.json({ proposal, breaches });
}
