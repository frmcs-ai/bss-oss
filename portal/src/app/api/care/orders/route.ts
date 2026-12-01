import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { MOCK_ORDERS } from "@/lib/mock/orders";

export const dynamic = "force-dynamic";

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  return NextResponse.json({ orders: MOCK_ORDERS });
}
