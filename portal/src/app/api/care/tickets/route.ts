import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { MOCK_TICKETS } from "@/lib/mock/tickets";

export const dynamic = "force-dynamic";

export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const url = new URL(req.url);
  const state = url.searchParams.get("state");
  const tickets = state ? MOCK_TICKETS.filter((t) => t.state === state) : MOCK_TICKETS;
  return NextResponse.json({ tickets });
}
