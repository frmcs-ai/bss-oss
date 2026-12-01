import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { MOCK_AUDIT, MOCK_TENANTS, MOCK_USERS } from "@/lib/mock/admin";

export const dynamic = "force-dynamic";

export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const url = new URL(req.url);
  const view = url.searchParams.get("view") ?? "summary";
  switch (view) {
    case "users":
      return NextResponse.json({ users: MOCK_USERS });
    case "audit":
      return NextResponse.json({ audit: MOCK_AUDIT });
    case "tenants":
      return NextResponse.json({ tenants: MOCK_TENANTS });
    default:
      return NextResponse.json({
        users: MOCK_USERS.length,
        audit: MOCK_AUDIT.slice(0, 10),
        tenants: MOCK_TENANTS,
      });
  }
}
