import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { deleteProfile, getProfile, getUsim } from "@/lib/sim/client";

export const dynamic = "force-dynamic";
const WRITE_ROLES = ["admin", "noc.engineer"] as const;
type Params = { params: Promise<{ iccid: string }> };

// GET returns the profile; ?usim=1 returns the full USIM personalization
// blob (the SIM-vendor / eUICC feed, carrying the real K/OPc).
export async function GET(req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const { iccid } = await params;
  const usim = new URL(req.url).searchParams.get("usim");
  try {
    if (usim) {
      await audit({
        actor: session.user?.email ?? "operator",
        action: "sim.profile.usim.read",
        target: iccid,
        outcome: "success",
      });
      return NextResponse.json({ usim: await getUsim(iccid) });
    }
    return NextResponse.json({ profile: await getProfile(iccid) });
  } catch (err) {
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}

export async function DELETE(_req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  const { iccid } = await params;
  try {
    await deleteProfile(iccid);
    await audit({
      actor: session.user?.email ?? "operator",
      action: "sim.profile.delete",
      target: iccid,
      outcome: "success",
    });
    return NextResponse.json({ ok: true });
  } catch (err) {
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
