import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { env } from "@/lib/env";
import { MOCK_AUDIT } from "@/lib/mock/admin";

export const dynamic = "force-dynamic";

interface HubEvent {
  eventId?: string;
  eventTime?: string;
  eventType?: string;
  event?: {
    actor?: { id?: string };
    action?: string;
    target?: { id?: string };
    outcome?: string;
    detail?: unknown;
  };
}

/**
 * Live audit log — every portal write emits a TMF688 PortalAudit event to
 * event-management. This reads them back from the hub and shapes them for
 * the Admin → Audit table. Falls back to the mock set if the hub is down.
 */
export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!env.TMF_EVENT_MGMT_URL) {
    return NextResponse.json({ live: false, audit: MOCK_AUDIT });
  }
  try {
    const res = await fetch(`${env.TMF_EVENT_MGMT_URL}/event?limit=200`, { cache: "no-store" });
    if (!res.ok) throw new Error(`hub ${res.status}`);
    const events = (await res.json()) as HubEvent[];
    const audit = events
      .filter((e) => e.eventType === "PortalAudit")
      .map((e) => {
        const ev = e.event ?? {};
        const detail = ev.detail
          ? Object.entries(ev.detail as Record<string, unknown>)
              .map(([k, v]) => `${k}=${typeof v === "string" ? v : JSON.stringify(v)}`)
              .join(" · ")
          : "";
        return {
          id: e.eventId ?? "",
          ts: e.eventTime ?? "",
          actor: ev.actor?.id ?? "?",
          action: ev.action ?? "?",
          target: ev.target?.id ?? "",
          outcome: (ev.outcome === "failure" ? "failure" : "success") as "success" | "failure",
          detail,
        };
      })
      .reverse(); // newest first
    return NextResponse.json({ live: true, audit });
  } catch (err) {
    return NextResponse.json({ live: false, audit: MOCK_AUDIT, error: (err as Error).message });
  }
}
