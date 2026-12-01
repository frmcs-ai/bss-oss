import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { getServiceMap } from "@/lib/obs/client";

export const dynamic = "force-dynamic";

// GET — the service map: RED (rate/errors/duration) per service + call edges.
export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  try {
    return NextResponse.json(await getServiceMap());
  } catch (err) {
    return NextResponse.json(
      { services: [], edges: [], traces: 0, error: (err as Error).message },
      { status: 502 },
    );
  }
}
