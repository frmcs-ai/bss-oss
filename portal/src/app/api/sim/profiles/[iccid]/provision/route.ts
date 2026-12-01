import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { provisionProfile } from "@/lib/sim/client";

export const dynamic = "force-dynamic";
const WRITE_ROLES = ["admin", "noc.engineer"] as const;
type Params = { params: Promise<{ iccid: string }> };

// POST pushes the SIM's credentials to the UDR (auth-only
// AuthenticationSubscription, via the provisioning-gateway). This is the
// operator-triggered retry for a create whose auto-push could not reach
// the gateway.
export async function POST(_req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  const { iccid } = await params;
  try {
    const profile = await provisionProfile(iccid);
    await audit({
      actor: session.user?.email ?? "operator",
      action: "sim.profile.udr.provision",
      target: iccid,
      outcome: "success",
      detail: { supi: `imsi-${profile.imsi}`, plmn: `${profile.mcc}${profile.mnc}` },
    });
    return NextResponse.json({ profile });
  } catch (err) {
    await audit({
      actor: session.user?.email ?? "operator",
      action: "sim.profile.udr.provision",
      target: iccid,
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
