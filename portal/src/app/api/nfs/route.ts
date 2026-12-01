import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { query } from "@/lib/prometheus";

export const dynamic = "force-dynamic";

interface NfRow {
  nf: string;
  namespace: string;
  up: boolean;
  instances: number;
}

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  try {
    // Per-NF up state from the 5g-core scrape jobs (one job per NF
    // class, label nf=<class>). Recording rule nf:up:by_nf maps to
    // max(up) per (nf, namespace).
    const [upRes, instRes] = await Promise.all([
      query("nf:up:by_nf"),
      query("count by (nf, namespace) (up{job=~\"5gc-.*\"})"),
    ]);
    const rows = new Map<string, NfRow>();
    const key = (m: Record<string, string>) => `${m.namespace ?? "?"}/${m.nf ?? "?"}`;
    for (const r of upRes) {
      const k = key(r.metric);
      rows.set(k, {
        nf: r.metric.nf ?? "?",
        namespace: r.metric.namespace ?? "?",
        up: Number(r.value[1]) === 1,
        instances: 0,
      });
    }
    for (const r of instRes) {
      const k = key(r.metric);
      const row = rows.get(k);
      if (row) row.instances = Number(r.value[1]);
    }
    return NextResponse.json({
      nfs: Array.from(rows.values()).sort((a, b) => a.nf.localeCompare(b.nf)),
    });
  } catch (err) {
    return NextResponse.json({ nfs: [], error: (err as Error).message }, { status: 502 });
  }
}
