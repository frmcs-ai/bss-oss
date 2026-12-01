import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { env } from "@/lib/env";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";

export const dynamic = "force-dynamic";

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!env.TMF_SERVICE_TEST_URL) {
    return NextResponse.json({ tests: [], note: "TMF_SERVICE_TEST_URL not set" });
  }
  try {
    const res = await fetch(env.TMF_SERVICE_TEST_URL + "/serviceTest", { cache: "no-store" });
    if (!res.ok) throw new Error(`upstream ${res.status}`);
    const tests = await res.json();
    return NextResponse.json({ tests });
  } catch (err) {
    return NextResponse.json({ tests: [], error: (err as Error).message }, { status: 502 });
  }
}

export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, ["noc.operator", "noc.engineer"])) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }
  if (!env.TMF_SERVICE_TEST_URL) {
    return NextResponse.json({ error: "TMF_SERVICE_TEST_URL not set" }, { status: 503 });
  }

  const body = await req.json();
  try {
    const res = await fetch(env.TMF_SERVICE_TEST_URL + "/serviceTest", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
    });
    const created = await res.json();
    await audit({
      actor: session.user.id,
      action: "service-test.run",
      target: created?.id ?? "unknown",
      outcome: res.ok ? "success" : "failure",
      detail: body,
    });
    return NextResponse.json(created, { status: res.status });
  } catch (err) {
    await audit({
      actor: session.user.id,
      action: "service-test.run",
      target: "—",
      outcome: "failure",
      detail: { error: (err as Error).message },
    });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
