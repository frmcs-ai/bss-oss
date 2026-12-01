import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { deleteMOI, listMOIs, putMOI } from "@/lib/mns/client";
import { nrmClass } from "@/lib/nrm/schema";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;

type Params = { params: Promise<{ className: string }> };

/** List instances of one TS 28.541 class from the Provisioning MnS. */
export async function GET(_req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const { className } = await params;
  if (!nrmClass(className)) {
    return NextResponse.json({ error: `unknown NRM class ${className}` }, { status: 404 });
  }
  try {
    const mois = await listMOIs(className);
    return NextResponse.json({
      live: true,
      canWrite: hasAnyRole(session.roles, WRITE_ROLES),
      mois,
    });
  } catch (err) {
    return NextResponse.json(
      { live: false, canWrite: false, mois: [], error: (err as Error).message },
      { status: 502 },
    );
  }
}

/** Upsert one MOI (TS 28.532 createMOI / modifyMOIAttributes). */
export async function PUT(req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  const { className } = await params;
  const cls = nrmClass(className);
  if (!cls) {
    return NextResponse.json({ error: `unknown NRM class ${className}` }, { status: 404 });
  }

  let body: { id?: string; attributes?: Record<string, unknown> };
  try {
    body = (await req.json()) as typeof body;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }
  if (!body.id || !/^[A-Za-z0-9._-]{1,64}$/.test(body.id)) {
    return NextResponse.json(
      { error: "id required (1-64 chars: letters, digits, . _ -)" },
      { status: 400 },
    );
  }
  if (!body.attributes || typeof body.attributes !== "object") {
    return NextResponse.json({ error: "attributes object required" }, { status: 400 });
  }
  // Schema guard: required attributes present, enums in range.
  for (const a of cls.attributes) {
    const v = body.attributes[a.name];
    if (a.required && (v === undefined || v === null || v === "")) {
      return NextResponse.json({ error: `${a.name} is required (${a.specRef})` }, { status: 400 });
    }
    if (v === undefined || v === null) continue;
    if (a.type === "enum" && a.options && !a.options.includes(String(v))) {
      return NextResponse.json(
        { error: `${a.name} must be one of ${a.options.join("|")} (${a.specRef})` },
        { status: 400 },
      );
    }
    if (a.type === "string" && a.pattern && !new RegExp(a.pattern).test(String(v))) {
      return NextResponse.json(
        { error: `${a.name} must match ${a.pattern} (${a.specRef})` },
        { status: 400 },
      );
    }
  }

  const actor = session.user?.email ?? "operator";
  try {
    const moi = await putMOI(className, body.id, body.attributes);
    await audit({
      actor,
      action: "config.nrm.put",
      target: `${className}/${body.id}`,
      outcome: "success",
      detail: { specRef: cls.specRef },
    });
    return NextResponse.json({ moi }, { status: 201 });
  } catch (err) {
    await audit({
      actor,
      action: "config.nrm.put",
      target: `${className}/${body.id}`,
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}

/** Delete one MOI (id via ?id=...) — TS 28.532 deleteMOI. */
export async function DELETE(req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  const { className } = await params;
  const id = new URL(req.url).searchParams.get("id");
  if (!nrmClass(className) || !id) {
    return NextResponse.json({ error: "unknown class or missing id" }, { status: 400 });
  }
  const actor = session.user?.email ?? "operator";
  try {
    await deleteMOI(className, id);
    await audit({
      actor,
      action: "config.nrm.delete",
      target: `${className}/${id}`,
      outcome: "success",
    });
    return NextResponse.json({ ok: true });
  } catch (err) {
    await audit({
      actor,
      action: "config.nrm.delete",
      target: `${className}/${id}`,
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
