import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { env } from "@/lib/env";

export const dynamic = "force-dynamic";

/**
 * Read-only view of the UPF's active PDU sessions and the PFCP rules the
 * SMF has installed (PDR/FAR/QER/URR, TS 29.244). This is OBSERVABILITY:
 * PDRs are runtime dataplane rules the SMF derives from the subscription
 * + policy — the OSS never provisions them directly. Populates only when
 * the UPF dataplane is Ready and carrying gNB/UE traffic.
 */
export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  try {
    const ctrl = new AbortController();
    const t = setTimeout(() => ctrl.abort(), 2500);
    const res = await fetch(`${env.UPF_URL}/api/upf/sessions`, { cache: "no-store", signal: ctrl.signal });
    clearTimeout(t);
    if (!res.ok) throw new Error(`UPF returned ${res.status}`);
    const body = (await res.json()) as { running?: boolean; sessions?: unknown[] };
    return NextResponse.json({
      live: true,
      running: !!body.running,
      sessions: body.sessions ?? [],
    });
  } catch (err) {
    // Honest unavailable state — the UPF isn't reachable/Ready. On the
    // BSS/OSS-only stack the DPDK dataplane doesn't run, so this is
    // expected until the full core is up with traffic.
    return NextResponse.json({
      live: false,
      running: false,
      sessions: [],
      reason: (err as Error).name === "AbortError" ? "UPF not reachable (timeout)" : (err as Error).message,
    });
  }
}
