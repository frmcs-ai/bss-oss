import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { deleteMOI, listMOIs, putMOI } from "@/lib/mns/client";
import {
  DEFAULT_CHARGING,
  DEFAULT_DNNS,
  DEFAULT_PLMNS,
  DEFAULT_SERVICES,
  DEFAULT_SNSSAIS,
  DEFAULT_TACS,
  DEFAULT_URSP,
  LIB_CLASS,
  type LibKind,
  chargingId,
  dnnId,
  plmnId,
  serviceId,
  snssaiId,
  tacId,
  urspId,
} from "@/lib/nrm/library";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;

type Params = { params: Promise<{ kind: string }> };

function classFor(kind: string): string | null {
  return LIB_CLASS[kind as LibKind] ?? null;
}

/** List the library; seed estate defaults on first use (empty MnS). */
export async function GET(_req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const { kind } = await params;
  const cls = classFor(kind);
  if (!cls) return NextResponse.json({ error: `unknown kind ${kind}` }, { status: 404 });

  const canWrite = hasAnyRole(session.roles, WRITE_ROLES);
  try {
    let mois = await listMOIs(cls);
    if (mois.length === 0 && canWrite) {
      // Seed once so the picker is never empty on a fresh estate.
      if (kind === "plmn") {
        for (const p of DEFAULT_PLMNS) await putMOI(cls, plmnId(p.mcc, p.mnc), { ...p });
      } else if (kind === "snssai") {
        for (const s of DEFAULT_SNSSAIS) await putMOI(cls, snssaiId(s.sst, s.sd), { ...s });
      } else if (kind === "tac") {
        for (const t of DEFAULT_TACS) await putMOI(cls, tacId(t.code), { ...t });
      } else if (kind === "dnn") {
        for (const d of DEFAULT_DNNS) await putMOI(cls, dnnId(d.name), { ...d });
      } else if (kind === "service") {
        for (const s of DEFAULT_SERVICES) await putMOI(cls, serviceId(s.name), { ...s });
      } else if (kind === "charging") {
        for (const c of DEFAULT_CHARGING) await putMOI(cls, chargingId(c.name), { ...c });
      } else if (kind === "ursp") {
        for (const u of DEFAULT_URSP) await putMOI(cls, urspId(u.name), { ...u });
      }
      mois = await listMOIs(cls);
    }
    const items = mois.map((m) => ({ id: m.id, ...m.attributes }));
    return NextResponse.json({ live: true, canWrite, items });
  } catch (err) {
    return NextResponse.json(
      { live: false, canWrite: false, items: [], error: (err as Error).message },
      { status: 502 },
    );
  }
}

/** Create / update one library entry. Body: {id, ...attributes}. */
export async function PUT(req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  const { kind } = await params;
  const cls = classFor(kind);
  if (!cls) return NextResponse.json({ error: `unknown kind ${kind}` }, { status: 404 });

  let body: Record<string, unknown> & { id?: string };
  try {
    body = (await req.json()) as typeof body;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }

  // Derive a stable id from the identity fields; ignore any client id.
  let id: string;
  const attrs: Record<string, unknown> = {};
  // A finite number is kept; anything blank/NaN is dropped so the
  // attribute is absent rather than 0.
  const num = (v: unknown): number | undefined => {
    if (v === undefined || v === null || v === "") return undefined;
    const n = Number(v);
    return Number.isFinite(n) ? n : undefined;
  };
  if (kind === "plmn") {
    const mcc = String(body.mcc ?? "");
    const mnc = String(body.mnc ?? "");
    if (!/^\d{3}$/.test(mcc) || !/^\d{2,3}$/.test(mnc)) {
      return NextResponse.json({ error: "mcc must be 3 digits, mnc 2-3 digits" }, { status: 400 });
    }
    id = plmnId(mcc, mnc);
    Object.assign(attrs, { mcc, mnc, label: body.label ?? "" });
  } else if (kind === "snssai") {
    const sst = Number(body.sst);
    const sd = body.sd ? String(body.sd) : undefined;
    if (!(sst >= 0 && sst <= 255)) {
      return NextResponse.json({ error: "sst must be 0..255" }, { status: 400 });
    }
    if (sd && !/^[0-9A-Fa-f]{6}$/.test(sd)) {
      return NextResponse.json({ error: "sd must be 6 hex chars" }, { status: 400 });
    }
    id = snssaiId(sst, sd);
    Object.assign(attrs, { sst, sd, label: body.label ?? "", sliceType: body.sliceType ?? "" });
  } else if (kind === "tac") {
    const code = String(body.code ?? "");
    if (!/^[0-9A-Fa-f]{6}$/.test(code)) {
      return NextResponse.json({ error: "tac code must be 6 hex chars (3-byte)" }, { status: 400 });
    }
    id = tacId(code);
    Object.assign(attrs, { code, label: body.label ?? "", area: body.area ?? "" });
  } else if (kind === "dnn") {
    const name = String(body.name ?? "").trim();
    if (!/^[A-Za-z0-9._-]{1,63}$/.test(name)) {
      return NextResponse.json({ error: "dnn name required (letters, digits, . _ -)" }, { status: 400 });
    }
    id = dnnId(name);
    Object.assign(attrs, {
      name,
      label: body.label ?? "",
      ipv4Pool: body.ipv4Pool ?? "",
      dns: body.dns ?? "",
    });
  } else if (kind === "service") {
    const name = String(body.name ?? "").trim();
    if (!/^[A-Za-z0-9._-]{1,63}$/.test(name)) {
      return NextResponse.json({ error: "service name required (letters, digits, . _ -)" }, { status: 400 });
    }
    // Optional QoS definition (TS 23.501 Table 5.7.4-1).
    const rt = body.resourceType ? String(body.resourceType) : undefined;
    if (rt && rt !== "GBR" && rt !== "NonGBR") {
      return NextResponse.json({ error: "resourceType must be GBR or NonGBR" }, { status: 400 });
    }
    id = serviceId(name);
    Object.assign(attrs, {
      name,
      label: body.label ?? "",
      category: body.category ?? "",
      fiveQi: num(body.fiveQi),
      resourceType: rt ?? "",
      arpPriority: num(body.arpPriority),
      gbrDlKbps: num(body.gbrDlKbps),
      gbrUlKbps: num(body.gbrUlKbps),
      mbrDlKbps: num(body.mbrDlKbps),
      mbrUlKbps: num(body.mbrUlKbps),
    });
  } else if (kind === "charging") {
    // Charging profile (TS 32.255 / 32.290 CHF).
    const name = String(body.name ?? "").trim();
    if (!/^[A-Za-z0-9_]{1,63}$/.test(name)) {
      return NextResponse.json({ error: "charging profile name required (letters, digits, _)" }, { status: 400 });
    }
    const method = body.chargingMethod ? String(body.chargingMethod) : undefined;
    if (method && method !== "online" && method !== "offline") {
      return NextResponse.json({ error: "chargingMethod must be online or offline" }, { status: 400 });
    }
    const fua = body.finalUnitAction ? String(body.finalUnitAction) : undefined;
    if (fua && !["terminate", "redirect", "restrict"].includes(fua)) {
      return NextResponse.json({ error: "finalUnitAction must be terminate|redirect|restrict" }, { status: 400 });
    }
    id = chargingId(name);
    Object.assign(attrs, {
      name,
      chargingMethod: method ?? "",
      ratingGroup: num(body.ratingGroup),
      measVolume: !!body.measVolume,
      measDuration: !!body.measDuration,
      volQuotaMb: num(body.volQuotaMb),
      timeQuotaMin: num(body.timeQuotaMin),
      finalUnitAction: fua ?? "",
      redirectUrl: body.redirectUrl ?? "",
    });
  } else {
    // ursp (TS 23.503 §6.6)
    const name = String(body.name ?? "").trim();
    if (!/^[A-Za-z0-9._-]{1,63}$/.test(name)) {
      return NextResponse.json({ error: "URSP rule name required (letters, digits, . _ -)" }, { status: 400 });
    }
    const tt = body.trafficType ? String(body.trafficType) : undefined;
    if (tt && !["app_id", "dnn", "fqdn", "ip_3tuple", "domain", "conn_cap"].includes(tt)) {
      return NextResponse.json({ error: "trafficType invalid (app_id|dnn|fqdn|ip_3tuple|domain|conn_cap)" }, { status: 400 });
    }
    const pst = body.pduSessionType ? String(body.pduSessionType) : undefined;
    if (pst && !["IPv4", "IPv6", "IPv4v6", "Unstructured"].includes(pst)) {
      return NextResponse.json({ error: "pduSessionType invalid (IPv4|IPv6|IPv4v6|Unstructured)" }, { status: 400 });
    }
    const at = body.accessType ? String(body.accessType) : undefined;
    if (at && !["3GPP", "non-3GPP", "any"].includes(at)) {
      return NextResponse.json({ error: "accessType invalid (3GPP|non-3GPP|any)" }, { status: 400 });
    }
    const sd = body.sd ? String(body.sd) : undefined;
    if (sd && !/^[0-9A-Fa-f]{6}$/.test(sd)) {
      return NextResponse.json({ error: "sd must be 6 hex chars" }, { status: 400 });
    }
    id = urspId(name);
    Object.assign(attrs, {
      name,
      precedence: num(body.precedence),
      trafficType: tt ?? "",
      trafficValue: body.trafficValue ?? "",
      sst: num(body.sst),
      sd: sd ?? "",
      dnn: body.dnn ?? "",
      pduSessionType: pst ?? "",
      accessType: at ?? "",
    });
  }

  try {
    const moi = await putMOI(cls, id, attrs);
    await audit({
      actor: session.user?.email ?? "operator",
      action: `config.library.${kind}.put`,
      target: id,
      outcome: "success",
    });
    return NextResponse.json({ item: { id: moi.id, ...moi.attributes } }, { status: 201 });
  } catch (err) {
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}

/** Delete one library entry (?id=...). */
export async function DELETE(req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  const { kind } = await params;
  const cls = classFor(kind);
  const id = new URL(req.url).searchParams.get("id");
  if (!cls || !id) return NextResponse.json({ error: "unknown kind or missing id" }, { status: 400 });
  try {
    await deleteMOI(cls, id);
    await audit({
      actor: session.user?.email ?? "operator",
      action: `config.library.${kind}.delete`,
      target: id,
      outcome: "success",
    });
    return NextResponse.json({ ok: true });
  } catch (err) {
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
