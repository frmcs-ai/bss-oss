import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { listMOIs } from "@/lib/mns/client";
import { NRM_CLASSES } from "@/lib/nrm/schema";

export const dynamic = "force-dynamic";

/**
 * Overview: instance counts per catalogued TS 28.541 class, straight
 * from the Provisioning MnS (TS 28.532). One upstream failure doesn't
 * blank the page — classes report count -1 with the error attached.
 */
export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  const counts = await Promise.all(
    NRM_CLASSES.map(async (c) => {
      try {
        const mois = await listMOIs(c.className);
        return { className: c.className, count: mois.length };
      } catch (err) {
        return { className: c.className, count: -1, error: (err as Error).message };
      }
    }),
  );
  const live = counts.some((c) => c.count >= 0);
  return NextResponse.json({ live, counts });
}
