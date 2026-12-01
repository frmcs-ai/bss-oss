import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { ackAlarm, clearAlarm, listAlarms, type Alarm } from "@/lib/mns/client";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";

export const dynamic = "force-dynamic";

export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  const url = new URL(req.url);
  const severity = url.searchParams.get("severity") ?? undefined;
  const cleared = url.searchParams.get("cleared");

  try {
    const alarms = await listAlarms({
      severity,
      cleared: cleared === null ? undefined : cleared === "true",
    });
    return NextResponse.json({ alarms });
  } catch (err) {
    // Surface the upstream failure but don't break the UI — return
    // empty list with the error in a separate field so the table can
    // show a banner.
    return NextResponse.json(
      { alarms: [] as Alarm[], error: (err as Error).message },
      { status: 502 },
    );
  }
}

export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, ["noc.operator", "noc.engineer"])) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  const body = (await req.json()) as {
    alarmId: string;
    op: "ack" | "clear";
    note?: string;
  };

  try {
    if (body.op === "ack") {
      await ackAlarm(body.alarmId, session.user.id, body.note);
    } else {
      await clearAlarm(body.alarmId, session.user.id, body.note);
    }
    await audit({
      actor: session.user.id,
      action: body.op === "ack" ? "alarm.ack" : "alarm.clear",
      target: body.alarmId,
      outcome: "success",
      detail: { note: body.note },
    });
    return NextResponse.json({ ok: true });
  } catch (err) {
    await audit({
      actor: session.user.id,
      action: body.op === "ack" ? "alarm.ack" : "alarm.clear",
      target: body.alarmId,
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
