import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { controlExecution, type ExecutionAction } from "@/lib/swlcm/client";
const WRITE_ROLES = ["admin", "noc.engineer"] as const;
const ACTIONS = new Set<ExecutionAction>(["pause", "resume", "promote", "rollback", "abort"]);
export async function POST(
  _: Request,
  context: { params: Promise<{ id: string; action: string }> },
) {
  const session = await auth();
  const actor = session?.user?.email;
  if (!session || !actor)
    return NextResponse.json(
      { error: "authenticated operator identity required" },
      { status: 401 },
    );
  if (!hasAnyRole(session.roles, WRITE_ROLES))
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  const { id, action } = await context.params;
  if (!ACTIONS.has(action as ExecutionAction))
    return NextResponse.json({ error: "unsupported execution action" }, { status: 400 });
  try {
    const execution = await controlExecution(actor, id, action as ExecutionAction);
    await audit({
      actor,
      action: `software.execution.${action}`,
      target: id,
      outcome: "success",
      detail: { externalRef: execution.externalRef },
    });
    return NextResponse.json(execution, { status: 202 });
  } catch (error) {
    return NextResponse.json({ error: (error as Error).message }, { status: 502 });
  }
}
