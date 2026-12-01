import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { MOCK_BALANCES, MOCK_BILL_CYCLES, MOCK_CDRS } from "@/lib/mock/charging";
import { MOCK_CHARGING_POLICIES } from "@/lib/mock/catalog";

export const dynamic = "force-dynamic";

export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const url = new URL(req.url);
  const view = url.searchParams.get("view") ?? "summary";
  switch (view) {
    case "cdrs":
      return NextResponse.json({ cdrs: MOCK_CDRS });
    case "balances":
      return NextResponse.json({ balances: MOCK_BALANCES });
    case "policies":
      return NextResponse.json({ policies: MOCK_CHARGING_POLICIES });
    case "cycles":
      return NextResponse.json({ cycles: MOCK_BILL_CYCLES });
    default:
      return NextResponse.json({
        cycles: MOCK_BILL_CYCLES,
        balanceCount: MOCK_BALANCES.length,
        recentCdrs: MOCK_CDRS.slice(0, 10),
      });
  }
}
