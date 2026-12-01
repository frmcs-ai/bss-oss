import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import {
  characteristic,
  createSubscriber,
  listResourceFunctions,
  type ResourceFunction,
  type SubscriberRequest,
} from "@/lib/provisioning/client";
import { MOCK_ACTIVATIONS, MOCK_DRIFT, type MockActivation } from "@/lib/mock/provisioning";
import { MOCK_ORDERS } from "@/lib/mock/orders";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;

/**
 * Render a gateway resourceFunction as an activation row. The Phase-1
 * gateway store only retains *successful* activations (a failed south
 * write rolls the record back), so every listed RF maps to the
 * completed Nudr write sequence the gateway performs (TS 29.505):
 * am-data → sm-data → smf-selection-subscription-data.
 */
function rfToActivation(rf: ResourceFunction): MockActivation {
  const supi = characteristic<string>(rf, "supi") ?? "?";
  const plmn = characteristic<string>(rf, "plmn") ?? "?";
  const base = `subscription-data/${supi}/${plmn}/provisioned-data`;
  // Derive the Nudr write sequence from the characteristics the RF
  // actually carries — the gateway writes am-data/sm-data/smf-sel only
  // with sessions, auth only with credentials, sm-policy-data only with
  // policy (TS 29.505 / 29.519). Reflecting that keeps the drill-down
  // honest for policy- or auth-only activations.
  const has = (n: string) =>
    Array.isArray(characteristic<unknown[]>(rf, n))
      ? (characteristic<unknown[]>(rf, n)?.length ?? 0) > 0
      : characteristic<unknown>(rf, n) != null;
  const steps: { step: string; outcome: "ok" }[] = [];
  if (has("auth")) steps.push({ step: `PUT subscription-data/${supi}/authentication-subscription`, outcome: "ok" });
  if (has("sessions")) {
    steps.push({ step: `PUT ${base}/am-data`, outcome: "ok" });
    steps.push({ step: `PUT ${base}/sm-data`, outcome: "ok" });
    steps.push({ step: `PUT ${base}/smf-selection-subscription-data`, outcome: "ok" });
  }
  if (has("policy")) steps.push({ step: `PUT policy-data/ues/${supi}/sm-data`, outcome: "ok" });
  const kind = has("sessions") ? "subscriber" : has("policy") ? "policy" : "auth";
  return {
    id: rf.id,
    orderId: rf.name ?? "-",
    ueId: supi,
    state: "completed",
    startedAt: "",
    nudrSteps: steps,
    live: true,
    kind,
  };
}

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  // Live activations from the gateway; fall back to the mock set so the
  // pages stay demonstrable when the gateway isn't deployed.
  try {
    const rfs = await listResourceFunctions();
    return NextResponse.json({
      live: true,
      canWrite: hasAnyRole(session.roles, WRITE_ROLES),
      orders: MOCK_ORDERS,
      activations: rfs.map(rfToActivation),
      drift: MOCK_DRIFT,
    });
  } catch (err) {
    return NextResponse.json({
      live: false,
      liveError: (err as Error).message,
      canWrite: false,
      orders: MOCK_ORDERS,
      activations: MOCK_ACTIVATIONS,
      drift: MOCK_DRIFT,
    });
  }
}

export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  let body: SubscriberRequest;
  try {
    body = (await req.json()) as SubscriberRequest;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  if (!body.supi || !body.plmn || !body.allowedNssai?.length) {
    return NextResponse.json(
      { error: "supi, plmn and at least one allowedNssai entry are required" },
      { status: 400 },
    );
  }

  try {
    const rf = await createSubscriber(body, `portal:${session.user?.email ?? "operator"}`);
    await audit({
      actor: session.user?.email ?? "operator",
      action: "provisioning.subscriber.create",
      target: body.supi,
      outcome: "success",
      detail: { rf: rf.id, plmn: body.plmn },
    });
    return NextResponse.json({ rf }, { status: 201 });
  } catch (err) {
    await audit({
      actor: session.user?.email ?? "operator",
      action: "provisioning.subscriber.create",
      target: body.supi,
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
