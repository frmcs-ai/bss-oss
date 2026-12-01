import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { env } from "@/lib/env";

export const dynamic = "force-dynamic";

export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!env.TMF_SERVICE_PROBLEM_URL) {
    return NextResponse.json({ problems: [], note: "TMF_SERVICE_PROBLEM_URL not set" });
  }
  try {
    const res = await fetch(env.TMF_SERVICE_PROBLEM_URL + "/serviceProblem", { cache: "no-store" });
    if (!res.ok) throw new Error(`upstream ${res.status}`);
    const problems = await res.json();
    return NextResponse.json({ problems });
  } catch (err) {
    return NextResponse.json({ problems: [], error: (err as Error).message }, { status: 502 });
  }
}
