import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { getSoftwareInventory } from "@/lib/swlcm/client";

export const dynamic = "force-dynamic";

export async function GET() {
  const session = await auth();
  const actor = session?.user?.email;
  if (!session || !actor) {
    return NextResponse.json(
      { error: "authenticated operator identity required" },
      { status: 401 },
    );
  }
  try {
    return NextResponse.json({ items: await getSoftwareInventory(actor) });
  } catch (error) {
    return NextResponse.json({ items: [], error: (error as Error).message }, { status: 502 });
  }
}
