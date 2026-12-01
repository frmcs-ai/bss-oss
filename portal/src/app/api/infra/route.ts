import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { audit } from "@/lib/audit";
import { hasAnyRole } from "@/lib/rbac";
import { env } from "@/lib/env";
import { SCENARIOS, getScenario } from "@/lib/infra/scenarios";
import { syncApp, getAppStatus } from "@/lib/nfvo/client";

export const dynamic = "force-dynamic";

const WRITE_ROLES = ["admin", "noc.engineer"] as const;

/**
 * GET — the scenario catalog plus per-scenario live state:
 *   - argo-sync scenarios (C/D): the Argo Application's sync/health
 *   - core-config scenarios (A/B): the running core's current upf_mode
 * State is best-effort; a missing backend yields state:"unknown" so the
 * cards still render (the catalog is always available).
 */
export async function GET() {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  const state = await Promise.all(
    SCENARIOS.map(async (s) => {
      if (s.deployVia === "argo-sync" && s.argoApp) {
        try {
          const app = await getAppStatus(s.argoApp);
          return {
            id: s.id,
            deployed: app.deployed,
            sync: app.syncStatus,
            health: app.healthStatus,
            members: app.members,
          };
        } catch {
          return { id: s.id, deployed: false, sync: "Unknown", health: "Unknown" };
        }
      }
      // core-config: read upf_mode off the monolithic core if reachable
      if (s.deployVia === "core-config" && env.CORE_CONFIG_URL) {
        try {
          const res = await fetch(`${env.CORE_CONFIG_URL}/api/network-config`, {
            cache: "no-store",
          });
          const cfg = (await res.json())?.config ?? {};
          const active = cfg.upf_mode === s.dataPlane;
          return { id: s.id, deployed: active, upfMode: cfg.upf_mode ?? "unknown" };
        } catch {
          return { id: s.id, deployed: false, upfMode: "unreachable" };
        }
      }
      return { id: s.id, deployed: false };
    }),
  );

  return NextResponse.json({
    scenarios: SCENARIOS,
    state,
    canWrite: hasAnyRole(session.roles, WRITE_ROLES),
    coreConfigured: Boolean(env.CORE_CONFIG_URL),
  });
}

interface DeployBody {
  action: "deploy";
  scenario: string;
  reason: string;
}

/**
 * POST — deploy one scenario combination:
 *   - argo-sync (C/D): Argo CD sync of the scenario's Application.
 *   - core-config (A/B): set infra_config.upf_mode (socket|pmd) on the
 *     running core, which flips the data-plane fast path.
 * RBAC-gated and audited, exactly like NF-Deployments.
 */
export async function POST(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  if (!hasAnyRole(session.roles, WRITE_ROLES)) {
    return NextResponse.json({ error: "forbidden" }, { status: 403 });
  }

  const body = (await req.json()) as DeployBody;
  const s = getScenario(body.scenario);
  if (!s) return NextResponse.json({ error: "unknown scenario" }, { status: 400 });

  const auditBase = {
    actor: session.user.id,
    action: "infra.deploy",
    target: s.id,
  };

  try {
    if (s.deployVia === "argo-sync" && s.argoApp) {
      await syncApp(s.argoApp, body.reason || `deploy ${s.id}`);
    } else if (s.deployVia === "core-config") {
      if (!env.CORE_CONFIG_URL) {
        return NextResponse.json(
          { error: "core not configured (set CORE_CONFIG_URL)" },
          { status: 503 },
        );
      }
      const res = await fetch(`${env.CORE_CONFIG_URL}/api/infra-config`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ upf_mode: s.dataPlane }),
      });
      if (!res.ok) throw new Error(`core config returned ${res.status}`);
    } else {
      return NextResponse.json({ error: "scenario has no deploy path" }, { status: 400 });
    }
    await audit({ ...auditBase, outcome: "success", detail: { via: s.deployVia } });
    return NextResponse.json({
      ok: true,
      // core-config flips take effect on UPF restart; tell the operator
      note:
        s.deployVia === "core-config"
          ? "UPF mode set — restart the UPF for the data-plane change to take effect."
          : "Argo sync triggered.",
    });
  } catch (err) {
    await audit({ ...auditBase, outcome: "failure", detail: { error: (err as Error).message } });
    return NextResponse.json({ error: (err as Error).message }, { status: 502 });
  }
}
