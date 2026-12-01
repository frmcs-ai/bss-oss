import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { hasAnyRole } from "@/lib/rbac";
import { propose } from "@/lib/intent/copilot";

export const dynamic = "force-dynamic";

/**
 * Intent Copilot: natural-language goal → a GROUNDED, reviewable
 * proposal of TS 28.312 networkKpi expectations. Propose-only — this
 * route has NO side effects; applying is a separate, explicit POST to
 * /api/intent that the operator triggers after reviewing the diff.
 */
export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  // Reasoning is read-only, but gate it to write-capable roles so a
  // proposal is only offered to someone who could actually apply it.
  if (!hasAnyRole(session.roles, ["admin", "noc.engineer"])) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  let body: { goal?: string };
  try {
    body = (await req.json()) as { goal?: string };
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  if (!body.goal || body.goal.trim().length < 3) {
    return NextResponse.json({ error: "goal is required" }, { status: 400 });
  }

  const proposal = await propose(body.goal.trim());
  return NextResponse.json({ proposal });
}
