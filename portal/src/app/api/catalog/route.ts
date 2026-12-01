import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import {
  MOCK_CHARGING_POLICIES,
  MOCK_PRODUCTS,
  MOCK_RESOURCE_SPECS,
  MOCK_SERVICE_SPECS,
  MOCK_SLICE_TEMPLATES,
} from "@/lib/mock/catalog";

export const dynamic = "force-dynamic";

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  return NextResponse.json({
    products: MOCK_PRODUCTS,
    services: MOCK_SERVICE_SPECS,
    resources: MOCK_RESOURCE_SPECS,
    slices: MOCK_SLICE_TEMPLATES,
    charging: MOCK_CHARGING_POLICIES,
  });
}
