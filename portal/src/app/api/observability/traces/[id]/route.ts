import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { analyzeTrace, getTrace } from "@/lib/obs/client";

export const dynamic = "force-dynamic";
type Params = { params: Promise<{ id: string }> };

// GET — one trace's spans (the waterfall) plus the deterministic RCA analysis.
export async function GET(_req: Request, { params }: Params) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const { id } = await params;
  try {
    const [trace, analysis] = await Promise.all([getTrace(id), analyzeTrace(id)]);
    return NextResponse.json({ trace, analysis });
  } catch (err) {
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
