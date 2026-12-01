import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { createPlan, listPlans, type CreatePlanInput } from "@/lib/swlcm/client";
export const dynamic = "force-dynamic";
const WRITE_ROLES = ["admin", "noc.engineer"] as const;
export async function GET() {
  const session = await auth();
  const actor = session?.user?.email;
  if (!session || !actor)
    return NextResponse.json(
      { error: "authenticated operator identity required" },
      { status: 401 },
    );
  try {
    return NextResponse.json({
      plans: await listPlans(actor),
      canWrite: hasAnyRole(session.roles, WRITE_ROLES),
    });
  } catch (error) {
    return NextResponse.json(
      { plans: [], canWrite: false, error: (error as Error).message },
      { status: 502 },
    );
  }
}
export async function POST(request: Request) {
  const session = await auth();
  const actor = session?.user?.email;
  if (!session || !actor)
    return NextResponse.json(
      { error: "authenticated operator identity required" },
      { status: 401 },
    );
  if (!hasAnyRole(session.roles, WRITE_ROLES))
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  const input = (await request.json()) as CreatePlanInput;
  try {
    const plan = await createPlan(actor, input);
    await audit({
      actor,
      action: "software.plan.create",
      target: plan.id,
      outcome: "success",
      detail: { release: plan.manifestId, executor: plan.executorId, targets: plan.targets },
    });
    return NextResponse.json(plan, { status: 201 });
  } catch (error) {
    return NextResponse.json({ error: (error as Error).message }, { status: 502 });
  }
}
