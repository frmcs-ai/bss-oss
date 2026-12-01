import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { createProfile, listProfiles, type SimProfile } from "@/lib/sim/client";

export const dynamic = "force-dynamic";
const WRITE_ROLES = ["admin", "noc.engineer"] as const;

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  try {
    const profiles = await listProfiles();
    return NextResponse.json({ live: true, canWrite: hasAnyRole(session.roles, WRITE_ROLES), profiles });
  } catch (err) {
    return NextResponse.json({ live: false, canWrite: false, profiles: [], error: (err as Error).message });
  }
}

export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  let body: Partial<SimProfile>;
  try {
    body = (await req.json()) as Partial<SimProfile>;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  try {
    const profile = await createProfile(body);
    await audit({
      actor: session.user?.email ?? "operator",
      action: "sim.profile.create",
      target: body.iccid ?? "?",
      outcome: "success",
      detail: { imsi: body.imsi, ri: body.routingIndicator, scheme: body.protectionScheme },
    });
    return NextResponse.json({ profile }, { status: 201 });
  } catch (err) {
    await audit({
      actor: session.user?.email ?? "operator",
      action: "sim.profile.create",
      target: body.iccid ?? "?",
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
