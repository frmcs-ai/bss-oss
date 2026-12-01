import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { getExecution } from "@/lib/swlcm/client";
export async function GET(_: Request, context: { params: Promise<{ id: string }> }) {
  const session = await auth();
  const actor = session?.user?.email;
  if (!session || !actor)
    return NextResponse.json(
      { error: "authenticated operator identity required" },
      { status: 401 },
    );
  try {
    return NextResponse.json(await getExecution(actor, (await context.params).id));
  } catch (error) {
    return NextResponse.json({ error: (error as Error).message }, { status: 502 });
  }
}
