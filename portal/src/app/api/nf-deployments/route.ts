import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { listNFs, scaleNF, syncApp, rollbackApp, type NF } from "@/lib/nfvo/client";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  try {
    const nfs = await listNFs();
    // Echo the caller's write capability so the client can gate the
    // scale/sync/rollback controls without a second round-trip.
    return NextResponse.json({ nfs, canWrite: hasAnyRole(session.roles, WRITE_ROLES) });
  } catch (err) {
    // Surface the upstream failure but keep the table renderable — empty
    // list plus the error in a separate field so the UI can show a banner.
    return NextResponse.json(
      { nfs: [] as NF[], canWrite: false, error: (err as Error).message },
      { status: 502 },
    );
  }
}

interface ScaleBody {
  action: "scale";
  namespace: string;
  name: string;
  replicas: number;
  reason: string;
}
interface SyncBody {
  action: "sync";
  app: string;
  reason: string;
}
interface RollbackBody {
  action: "rollback";
  app: string;
  revision?: number;
  reason: string;
}
type PostBody = ScaleBody | SyncBody | RollbackBody;

export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  const body = (await req.json()) as PostBody;
  const target =
    body.action === "scale" ? `${body.namespace}/${body.name}` : body.app;
  const action = `deployment.${body.action}`;

  try {
    if (body.action === "scale") {
      await scaleNF(body.namespace, body.name, body.replicas, body.reason);
    } else if (body.action === "sync") {
      await syncApp(body.app, body.reason);
    } else {
      await rollbackApp(body.app, body.revision, body.reason);
    }
    await audit({
      actor: session.user.id,
      action,
      target,
      outcome: "success",
      detail: { reason: body.reason },
    });
    return NextResponse.json({ ok: true });
  } catch (err) {
    await audit({
      actor: session.user.id,
      action,
      target,
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
