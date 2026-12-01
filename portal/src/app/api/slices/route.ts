import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { query } from "@/lib/prometheus";

export const dynamic = "force-dynamic";

interface SliceRow {
  sst: string;
  sd: string;
  registeredUe: number;
  activeSessions: number;
  upfBps: number;
}

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  try {
    const [reg, sess, thr] = await Promise.all([
      query("slice:registered_subscribers"),
      query("slice:active_sessions"),
      query("slice:upf_throughput_bps"),
    ]);

    const slices = new Map<string, SliceRow>();
    const key = (m: Record<string, string>) => `${m.sst ?? "?"}/${m.sd ?? "0x000000"}`;
    const seed = (m: Record<string, string>) => {
      const k = key(m);
      let row = slices.get(k);
      if (!row) {
        row = {
          sst: m.sst ?? "?",
          sd: m.sd ?? "0x000000",
          registeredUe: 0,
          activeSessions: 0,
          upfBps: 0,
        };
        slices.set(k, row);
      }
      return row;
    };
    for (const r of reg) seed(r.metric).registeredUe = Number(r.value[1]);
    for (const r of sess) seed(r.metric).activeSessions = Number(r.value[1]);
    for (const r of thr) seed(r.metric).upfBps = Number(r.value[1]);

    return NextResponse.json({
      slices: Array.from(slices.values()).sort((a, b) => b.registeredUe - a.registeredUe),
    });
  } catch (err) {
    return NextResponse.json({ slices: [], error: (err as Error).message }, { status: 502 });
  }
}
