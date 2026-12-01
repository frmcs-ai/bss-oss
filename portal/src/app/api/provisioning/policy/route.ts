import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import {
  createSubscriber,
  type Nssai,
  type PolicySpec,
  type SubscriberRequest,
} from "@/lib/provisioning/client";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;

interface PolicyRequest {
  supi: string;
  plmn: string;
  policy: PolicySpec[];
}

/**
 * Provision per-subscriber SM Policy Data (TS 29.519) — the PCF's
 * policy-control layer. Each rule binds a service (allowedServices) on a
 * DNN to a QoS (authorized GBR) and a charging method (online/offline).
 * The gateway maps it to the UDR's policy-data write; the PCF reads it
 * and folds it into the SmPolicyDecision the SMF compiles into the
 * session's PDR/QER/URR. The OSS provisions the intent, never the
 * runtime PFCP rules.
 *
 * This is a policy-only activation: it carries no `sessions`
 * characteristic, so the gateway writes ONLY sm-policy-data and leaves
 * the subscriber's connectivity datasets (am-data/sm-data) untouched.
 * The allowedNssai it sends is validation context (the slices the policy
 * touches must be well-formed); with no sessions the gateway does not
 * rewrite am-data.
 */
export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  let body: PolicyRequest;
  try {
    body = (await req.json()) as PolicyRequest;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  if (!body.supi || !body.plmn || !body.policy?.length) {
    return NextResponse.json(
      { error: "supi, plmn and at least one policy rule are required" },
      { status: 400 },
    );
  }
  for (let i = 0; i < body.policy.length; i++) {
    const r = body.policy[i]!;
    if (!r.dnn) {
      return NextResponse.json({ error: `policy ${i}: dnn required` }, { status: 400 });
    }
    if ((r.gbrUplink ? 1 : 0) !== (r.gbrDownlink ? 1 : 0)) {
      return NextResponse.json(
        { error: `policy ${i}: GBR uplink/downlink must be set together` },
        { status: 400 },
      );
    }
  }

  // Derive the allowed-nssai validation context from the slices the
  // policy touches (unique; first marked default).
  const seen = new Set<string>();
  const allowedNssai: Nssai[] = [];
  for (const r of body.policy) {
    const key = r.sd ? `${r.sst}-${r.sd}` : `${r.sst}`;
    if (seen.has(key)) continue;
    seen.add(key);
    allowedNssai.push({ sst: r.sst, sd: r.sd || undefined, default: allowedNssai.length === 0 });
  }

  const request: SubscriberRequest = {
    supi: body.supi,
    plmn: body.plmn,
    allowedNssai,
    policy: body.policy.map((r) => ({
      sst: r.sst,
      sd: r.sd || undefined,
      dnn: r.dnn,
      allowedServices: r.allowedServices?.length ? r.allowedServices : undefined,
      gbrUplink: r.gbrUplink || undefined,
      gbrDownlink: r.gbrDownlink || undefined,
      online: r.online || undefined,
      offline: r.offline || undefined,
    })),
  };

  try {
    const rf = await createSubscriber(request, `portal:${session.user?.email ?? "operator"}`);
    await audit({
      actor: session.user?.email ?? "operator",
      action: "provisioning.policy.create",
      target: body.supi,
      outcome: "success",
      detail: { rf: rf.id, plmn: body.plmn, rules: body.policy.length },
    });
    return NextResponse.json({ rf }, { status: 201 });
  } catch (err) {
    await audit({
      actor: session.user?.email ?? "operator",
      action: "provisioning.policy.create",
      target: body.supi,
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
