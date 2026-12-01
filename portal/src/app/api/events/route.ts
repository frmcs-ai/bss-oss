import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { env } from "@/lib/env";

export const dynamic = "force-dynamic";

/**
 * Read the TMF688 event hub (event-management) — the spine every
 * provisioning / config / intent action is audited on. Read-only.
 */
export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!env.TMF_EVENT_MGMT_URL) {
    return NextResponse.json({ live: false, events: [], error: "no event hub configured" });
  }
  const limit = new URL(req.url).searchParams.get("limit") ?? "20";
  try {
    const res = await fetch(`${env.TMF_EVENT_MGMT_URL}/event?limit=${encodeURIComponent(limit)}`, {
      cache: "no-store",
    });
    if (!res.ok) throw new Error(`hub returned ${res.status}`);
    const events = (await res.json()) as unknown[];
    return NextResponse.json({ live: true, events });
  } catch (err) {
    return NextResponse.json({ live: false, events: [], error: (err as Error).message }, { status: 502 });
  }
}
