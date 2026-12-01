import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { listTraces, type TraceSummary } from "@/lib/obs/client";

export const dynamic = "force-dynamic";

// GET — recent distributed-trace summaries (newest first).
export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const limit = Number(new URL(req.url).searchParams.get("limit") ?? "100") || 100;
  try {
    return NextResponse.json({ traces: await listTraces(limit) });
  } catch (err) {
    return NextResponse.json(
      { traces: [] as TraceSummary[], error: (err as Error).message },
      { status: 502 },
    );
  }
}
