import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import {
  characteristic,
  getResourceFunction,
  updateResourceFunction,
  type Nssai,
  type PolicySpec,
  type SessionSpec,
  type SubscriberRequest,
} from "@/lib/provisioning/client";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;
type Params = { params: Promise<{ id: string }> };

/**
 * GET one activation's characteristics, mapped into the shape the
 * provisioning forms consume — so an operator can re-open a provisioned
 * subscriber/policy, change it, and re-provision. Auth is write-only
 * (the RF store redacts K); we surface only whether credentials exist.
 */
export async function GET(_req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const { id } = await params;
  try {
    const rf = await getResourceFunction(id);
    const sessions = characteristic<SessionSpec[]>(rf, "sessions") ?? [];
    const policy = characteristic<PolicySpec[]>(rf, "policy") ?? [];
    const kind = sessions.length ? "subscriber" : policy.length ? "policy" : "auth";
    return NextResponse.json({
      id: rf.id,
      kind,
      supi: characteristic<string>(rf, "supi") ?? "",
      plmn: characteristic<string>(rf, "plmn") ?? "",
      allowedNssai: characteristic<Nssai[]>(rf, "allowedNssai") ?? [],
      ueAmbrUplink: characteristic<string>(rf, "ueAmbrUplink") ?? "",
      ueAmbrDownlink: characteristic<string>(rf, "ueAmbrDownlink") ?? "",
      sessions,
      policy,
      authProvisioned: characteristic<unknown>(rf, "auth") != null,
    });
  } catch (err) {
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}

/** PATCH the activation — re-provision with the edited characteristics. */
export async function PATCH(req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  const { id } = await params;

  let body: SubscriberRequest;
  try {
    body = (await req.json()) as SubscriberRequest;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  if (!body.supi || !body.plmn || !body.allowedNssai?.length) {
    return NextResponse.json({ error: "supi, plmn and at least one allowedNssai entry are required" }, { status: 400 });
  }

  try {
    const rf = await updateResourceFunction(id, body, `portal:${session.user?.email ?? "operator"}`);
    await audit({
      actor: session.user?.email ?? "operator",
      action: "provisioning.activation.update",
      target: body.supi,
      outcome: "success",
      detail: { rf: id },
    });
    return NextResponse.json({ rf });
  } catch (err) {
    await audit({
      actor: session.user?.email ?? "operator",
      action: "provisioning.activation.update",
      target: body.supi,
      outcome: "failure",
      detail: { rf: id, error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
