import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { approvePlan, executePlan } from "@/lib/swlcm/client";
const WRITE_ROLES = ["admin", "noc.engineer"] as const;
export async function POST(
  request: Request,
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
  try {
    const result =
      action === "approve"
        ? await approvePlan(actor, id, ((await request.json()) as { reason?: string }).reason ?? "")
        : action === "execute"
          ? await executePlan(actor, id)
          : null;
    if (!result) return NextResponse.json({ error: "unsupported plan action" }, { status: 400 });
    await audit({
      actor,
      action: `software.plan.${action}`,
      target: id,
      outcome: "success",
      detail: {},
    });
    return NextResponse.json(result, { status: action === "execute" ? 202 : 200 });
  } catch (error) {
    return NextResponse.json({ error: (error as Error).message }, { status: 502 });
  }
}
