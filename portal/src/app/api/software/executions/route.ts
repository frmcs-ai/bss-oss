import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { hasAnyRole } from "@/lib/rbac";
import { listExecutions } from "@/lib/swlcm/client";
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
      executions: await listExecutions(actor),
      canWrite: hasAnyRole(session.roles, WRITE_ROLES),
    });
  } catch (error) {
    return NextResponse.json(
      { executions: [], canWrite: false, error: (error as Error).message },
      { status: 502 },
    );
  }
}
