import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { findSubscriber } from "@/lib/mock/subscribers";
import { MOCK_BILLS } from "@/lib/mock/bills";
import { MOCK_TICKETS } from "@/lib/mock/tickets";
import { MOCK_BALANCES } from "@/lib/mock/charging";
import { MOCK_ORDERS } from "@/lib/mock/orders";

export const dynamic = "force-dynamic";

export async function GET(_req: Request, ctx: { params: Promise<{ id: string }> }) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  const { id } = await ctx.params;
  const sub = findSubscriber(id);
  if (!sub) return NextResponse.json({ error: "not found" }, { status: 404 });

  return NextResponse.json({
    subscriber: sub,
    bills: MOCK_BILLS.filter((b) => b.subscriberId === sub.id || b.accountId === sub.accountId),
    tickets: MOCK_TICKETS.filter((t) => t.subscriberId === sub.id || t.accountId === sub.accountId),
    balances: MOCK_BALANCES.filter((b) => b.subscriberId === sub.id || b.accountId === sub.accountId),
    orders: MOCK_ORDERS.filter((o) => o.subscriberId === sub.id || o.accountId === sub.accountId),
  });
}
