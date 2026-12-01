import { createHash } from "node:crypto";
import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { createSubscriber, type Nssai, type SessionSpec } from "@/lib/provisioning/client";

export const dynamic = "force-dynamic";
export const maxDuration = 300;

const WRITE_ROLES = ["admin", "noc.engineer"] as const;
const MAX_COUNT = 500;

interface BulkBody {
  imsiStart: string; // "imsi-001011234560001"
  count: number;
  template: {
    plmn: string;
    allowedNssai: Nssai[];
    ueAmbrUplink?: string;
    ueAmbrDownlink?: string;
    sessions: SessionSpec[];
  };
  auth?: {
    mode: "none" | "derive" | "fixed";
    method?: "5G_AKA" | "EAP_AKA_PRIME" | "EAP_TLS";
    kdfVersion?: string; // for "derive" (default v1 — matches the sa-tester)
    k?: string; // for "fixed"
    opc?: string;
    amf?: string;
  };
}

/**
 * Derive K/OPc for one IMSI, matching the sa-tester baseline KDF:
 *   K   = hex(sha256(imsi || "MMT-K-"   || kdf_version)[:16])
 *   OPc = hex(sha256(imsi || "MMT-OPc-" || kdf_version)[:16])
 * `imsi` is the bare 15-digit string (no "imsi-" prefix). [:16] = first
 * 16 bytes = 32 hex chars (a 128-bit key).
 */
function derive(imsiDigits: string, kdf: string): { k: string; opc: string } {
  const h = (tag: string) =>
    createHash("sha256").update(imsiDigits + tag + kdf).digest("hex").slice(0, 32);
  return { k: h("MMT-K-"), opc: h("MMT-OPc-") };
}

export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  let body: BulkBody;
  try {
    body = (await req.json()) as BulkBody;
  } catch {
    return NextResponse.json({ error: "malformed JSON body" }, { status: 400 });
  }

  const { imsiStart, count, template } = body;
  const m = /^imsi-(\d{6,20})$/.exec(imsiStart ?? "");
  if (!m) return NextResponse.json({ error: "imsiStart must be imsi-<digits>" }, { status: 400 });
  if (!Number.isInteger(count) || count < 1 || count > MAX_COUNT) {
    return NextResponse.json({ error: `count must be 1..${MAX_COUNT}` }, { status: 400 });
  }
  if (!template?.plmn || !template.allowedNssai?.length) {
    return NextResponse.json({ error: "template needs plmn and at least one slice" }, { status: 400 });
  }

  const digits = m[1]!;
  const width = digits.length;
  const base = BigInt(digits);
  const authCfg = body.auth ?? { mode: "none" };
  const kdf = authCfg.kdfVersion || "v1";
  const actor = session.user?.email ?? "operator";

  const results: { supi: string; ok: boolean; rf?: string; error?: string }[] = [];
  let succeeded = 0;

  // Sequential: keeps the gateway/UDR load steady and the results ordered.
  for (let i = 0; i < count; i++) {
    const imsiDigits = (base + BigInt(i)).toString().padStart(width, "0");
    const supi = `imsi-${imsiDigits}`;

    let authField: { authenticationMethod: "5G_AKA" | "EAP_AKA_PRIME" | "EAP_TLS"; k: string; opc?: string; amf?: string } | undefined;
    if (authCfg.mode !== "none") {
      const cred = authCfg.mode === "derive" ? derive(imsiDigits, kdf) : { k: authCfg.k ?? "", opc: authCfg.opc };
      if (cred.k) {
        authField = {
          authenticationMethod: authCfg.method ?? "5G_AKA",
          k: cred.k,
          opc: cred.opc || undefined,
          amf: authCfg.amf,
        };
      }
    }

    const reqBody = {
      supi,
      plmn: template.plmn,
      ueAmbrUplink: template.ueAmbrUplink,
      ueAmbrDownlink: template.ueAmbrDownlink,
      allowedNssai: template.allowedNssai,
      sessions: template.sessions,
      ...(authField ? { auth: authField } : {}),
    };
    try {
      const rf = await createSubscriber(reqBody, `portal-bulk:${actor}`);
      results.push({ supi, ok: true, rf: rf.id });
      succeeded++;
    } catch (err) {
      results.push({ supi, ok: false, error: (err as Error).message });
    }
  }

  await audit({
    actor,
    action: "provisioning.subscriber.bulk",
    target: `${imsiStart}+${count}`,
    outcome: succeeded === count ? "success" : "failure",
    detail: { succeeded, failed: count - succeeded, plmn: template.plmn, authMode: authCfg.mode },
  });

  return NextResponse.json({
    total: count,
    succeeded,
    failed: count - succeeded,
    results,
  });
}
