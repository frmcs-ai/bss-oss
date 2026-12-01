import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { listReleases, registerRelease, type ReleaseManifest } from "@/lib/swlcm/client";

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
      releases: await listReleases(actor),
      canWrite: hasAnyRole(session.roles, WRITE_ROLES),
    });
  } catch (error) {
    return NextResponse.json(
      { releases: [], canWrite: false, error: (error as Error).message },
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
  const input = (await request.json()) as ReleaseManifest;
  try {
    const release = await registerRelease(actor, input);
    await audit({
      actor,
      action: "software.release.register",
      target: release.id,
      outcome: "success",
      detail: { version: release.version, artifacts: release.artifacts.length },
    });
    return NextResponse.json(release, { status: 201 });
  } catch (error) {
    await audit({
      actor,
      action: "software.release.register",
      target: input.id,
      outcome: "failure",
      detail: { error: (error as Error).message },
    });
    return NextResponse.json({ error: (error as Error).message }, { status: 502 });
  }
}
