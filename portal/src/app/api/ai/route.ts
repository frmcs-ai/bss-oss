import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { MOCK_INFERENCE, MOCK_MODELS, MOCK_TRAINING_JOBS } from "@/lib/mock/ai";

export const dynamic = "force-dynamic";

export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const url = new URL(req.url);
  const view = url.searchParams.get("view") ?? "models";
  switch (view) {
    case "training":
      return NextResponse.json({ jobs: MOCK_TRAINING_JOBS });
    case "inference":
      return NextResponse.json({ endpoints: MOCK_INFERENCE });
    case "models":
    default:
      return NextResponse.json({ models: MOCK_MODELS });
  }
}
