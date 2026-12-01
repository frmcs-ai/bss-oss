import { NextResponse } from "next/server";
import { auth } from "@/lib/auth";
import { query } from "@/lib/prometheus";

export const dynamic = "force-dynamic";

const ALLOWED = new Set([
  // Whitelist of queries the NOC overview is allowed to run. Locks
  // the BFF down so the portal can't be turned into a free
  // Prometheus proxy — that path is intentionally not exposed.
  "criticalAlarms",
  "majorAlarms",
  "minorAlarms",
  "onlineCcrP99",
  "onlineCcrSuccess",
  "offlineCdrRate",
  "tmf664Errors",
  "nfsUp",
  "registeredUe",
  "activeSessions",
  "upfThroughput",
  "alarmCacheRatio",
]);

const PROMQL: Record<string, string> = {
  criticalAlarms: 'sum(mns_northbound_alarm_count{severity="critical",cleared="false"})',
  majorAlarms: 'sum(mns_northbound_alarm_count{severity="major",cleared="false"})',
  minorAlarms: 'sum(mns_northbound_alarm_count{severity="minor",cleared="false"})',
  onlineCcrP99: 'cm:nchf_ccr_duration_seconds:p99_5m{path="online"}',
  onlineCcrSuccess:
    'sum(rate(charging_mediation_nchf_ccr_total{path="online",code=~"2.."}[5m])) / sum(rate(charging_mediation_nchf_ccr_total{path="online"}[5m]))',
  offlineCdrRate: "cm:cdr_offline:rate5m",
  tmf664Errors:
    'sum(rate(provisioning_gateway_tmf664_total{code!~"2.."}[5m])) / sum(rate(provisioning_gateway_tmf664_total[5m]))',
  nfsUp: 'sum(nf:up:by_nf == 1) or vector(0)',
  registeredUe: "sum(slice:registered_subscribers)",
  activeSessions: "sum(slice:active_sessions)",
  upfThroughput: "sum(slice:upf_throughput_bps)",
  alarmCacheRatio: "mns:alarm_cache_used_ratio",
};

export async function GET(req: Request) {
  const session = await auth();
  if (!session) return NextResponse.json({ error: "unauthorized" }, { status: 401 });

  const url = new URL(req.url);
  const name = url.searchParams.get("q") ?? "";
  if (!ALLOWED.has(name)) {
    return NextResponse.json({ error: "unknown query" }, { status: 400 });
  }

  try {
    const result = await query(PROMQL[name]!);
    return NextResponse.json({ result });
  } catch (err) {
    return NextResponse.json({ error: (err as Error).message, result: [] }, { status: 502 });
  }
}
