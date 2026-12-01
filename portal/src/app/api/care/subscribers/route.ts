import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { searchSubscribers } from "@/lib/mock/subscribers";

export const dynamic = "force-dynamic";

export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const q = new URL(req.url).searchParams.get("q") ?? "";
  return NextResponse.json({ subscribers: searchSubscribers(q) });
}
