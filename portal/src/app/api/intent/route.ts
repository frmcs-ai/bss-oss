import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { createIntent, listIntents, type Expectation } from "@/lib/intent/client";
import { MOCK_INTENTS } from "@/lib/mock/intents";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  try {
    const intents = await listIntents();
    return NextResponse.json({ live: true, canWrite: hasAnyRole(session.roles, WRITE_ROLES), intents });
  } catch {
    // Keep the pages demonstrable when intent-oss isn't reachable.
    return NextResponse.json({ live: false, canWrite: false, intents: MOCK_INTENTS });
  }
}

/** Apply an intent (the copilot's reviewed proposal, or a hand edit). */
export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  let body: { name?: string; intentExpectation?: Expectation[] };
  try {
    body = (await req.json()) as typeof body;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  if (!body.intentExpectation?.length) {
    return NextResponse.json({ error: "intentExpectation[] required" }, { status: 400 });
  }

  const actor = session.user?.email ?? "operator";
  try {
    const intent = await createIntent({ name: body.name, intentExpectation: body.intentExpectation });
    await audit({
      actor,
      action: "intent.create",
      target: intent.id,
      outcome: "success",
      detail: { expectations: body.intentExpectation.length },
    });
    return NextResponse.json({ intent }, { status: 201 });
  } catch (err) {
    await audit({
      actor,
      action: "intent.create",
      target: body.name ?? "intent",
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
