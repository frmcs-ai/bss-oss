"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Activity, ArrowDownUp, Radio } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";

interface Pdr {
  pdrId: number;
  precedence: number;
  pdiSource: number;
  qfi: number;
  farId: number;
  qerId?: number;
  urrId?: number;
  sdfRules?: string;
}
interface Far {
  farId: number;
  action: number;
  dstIface: number;
  teid?: number;
  peerAddr?: string;
}
interface Qer {
  qerId: number;
  qfi: number;
  gateUl: number;
  gateDl: number;
  mbrUl: number;
  mbrDl: number;
  gbrUl: number;
  gbrDl: number;
}
interface Urr {
  urrId: number;
  volUl: number;
  volDl: number;
  pktUl: number;
  pktDl: number;
}
interface Session {
  imsi: string;
  pduSessionId: number;
  dnn: string;
  sst: number;
  sd: number;
  ueAddr: string;
  pdnType: number;
  pdrs: Pdr[];
  fars: Far[];
  qers: Qer[];
  urrs: Urr[];
}
interface Resp {
  live: boolean;
  running: boolean;
  sessions: Session[];
  reason?: string;
}

const SAMPLE: Session = {
  imsi: "imsi-001011234560001",
  pduSessionId: 5,
  dnn: "internet",
  sst: 1,
  sd: 1,
  ueAddr: "10.45.0.2",
  pdnType: 1,
  pdrs: [
    { pdrId: 1, precedence: 255, pdiSource: 0, qfi: 9, farId: 1, qerId: 1, urrId: 1, sdfRules: "permit out ip from any to assigned" },
    { pdrId: 2, precedence: 255, pdiSource: 1, qfi: 9, farId: 2, qerId: 1, urrId: 1 },
  ],
  fars: [
    { farId: 1, action: 2, dstIface: 1, teid: 0, peerAddr: "" },
    { farId: 2, action: 2, dstIface: 0, teid: 0x1a2b3c, peerAddr: "10.44.0.10" },
  ],
  qers: [{ qerId: 1, qfi: 9, gateUl: 0, gateDl: 0, mbrUl: 100000000, mbrDl: 500000000, gbrUl: 0, gbrDl: 0 }],
  urrs: [{ urrId: 1, volUl: 0, volDl: 0, pktUl: 0, pktDl: 0 }],
};

const IFACE = ["Access (N3)", "Core (N6)", "SGi-LAN", "CP", "LI"];
const ACTION = (a: number) => (a & 2 ? "FORW" : a & 1 ? "DROP" : a & 4 ? "BUFF" : `0x${a.toString(16)}`);

export default function Page() {
  const [showSample, setShowSample] = useState(false);
  const { data, isLoading } = useQuery({
    queryKey: ["upf.sessions"],
    queryFn: async () => (await (await fetch("/api/sessions")).json()) as Resp,
    refetchInterval: 10_000,
  });

  const sessions = showSample ? [SAMPLE] : (data?.sessions ?? []);
  const live = data?.live && data.running;

  return (
    <div className="space-y-6">
      <PageHeader
        title="PDU sessions & PFCP rules"
        subtitle="Live, read-only view of the UPF dataplane — the PDR/FAR/QER/URR rules (TS 29.244) the SMF installs per active session. Runtime observability; not provisioning."
      />

      <div className="flex flex-wrap items-center gap-3">
        {data ? (
          live ? (
            <Badge variant="cleared">live — UPF dataplane</Badge>
          ) : (
            <Badge variant="warning">UPF not carrying sessions</Badge>
          )
        ) : null}
        <label className="flex items-center gap-2 text-xs text-muted-foreground">
          <input type="checkbox" checked={showSample} onChange={(e) => setShowSample(e.target.checked)} />
          show sample layout
        </label>
        {showSample ? <Badge variant="outline">SAMPLE — illustrative, not live</Badge> : null}
      </div>

      {isLoading ? (
        <Skeleton className="h-40" />
      ) : sessions.length === 0 ? (
        <Card>
          <CardContent className="space-y-2 p-6 text-sm">
            <div className="flex items-center gap-2 font-medium">
              <Radio className="size-4" /> No active PDU sessions
            </div>
            <p className="text-muted-foreground">
              This is a live view of the UPF&apos;s installed PFCP rules. It populates when the{" "}
              <span className="font-mono">upf</span> dataplane is Ready and carrying gNB/UE traffic —
              PDRs are runtime rules the SMF derives from the subscription + policy at PDU-session
              establishment, not something the OSS provisions.
            </p>
            {data && !data.live ? (
              <p className="font-mono text-[11px] text-muted-foreground">
                UPF readout unavailable{data.reason ? ` — ${data.reason}` : ""} (the DPDK dataplane
                does not run on the BSS/OSS-only stack).
              </p>
            ) : null}
            <p className="text-xs text-muted-foreground">
              Tick <span className="font-medium">show sample layout</span> above to preview the view
              with an illustrative session.
            </p>
          </CardContent>
        </Card>
      ) : (
        <div className="space-y-4">
          <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
            <Kpi icon={<Activity className="size-4" />} label="Active sessions" value={sessions.length} />
            <Kpi icon={<ArrowDownUp className="size-4" />} label="Installed PDRs" value={sessions.reduce((n, s) => n + s.pdrs.length, 0)} />
            <Kpi label="DNNs" value={new Set(sessions.map((s) => s.dnn)).size} />
            <Kpi label="Slices" value={new Set(sessions.map((s) => `${s.sst}/${s.sd}`)).size} />
          </section>

          {sessions.map((s) => (
            <SessionCard key={`${s.imsi}-${s.pduSessionId}`} s={s} />
          ))}
        </div>
      )}
    </div>
  );
}

function SessionCard({ s }: { s: Session }) {
  return (
    <Card>
      <CardHeader className="pb-2">
        <CardTitle className="flex flex-wrap items-center gap-2 text-sm">
          <span className="font-mono">{s.imsi}</span>
          <Badge variant="outline">PSI {s.pduSessionId}</Badge>
          <Badge variant="outline">{s.dnn}</Badge>
          <Badge variant="outline">
            SST{s.sst}/{s.sd.toString().padStart(6, "0")}
          </Badge>
          {s.ueAddr ? <span className="font-mono text-xs text-muted-foreground">{s.ueAddr}</span> : null}
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-3 text-xs">
        <RuleTable
          title="PDRs — Packet Detection Rules (TS 29.244 §7.5.2)"
          head={["PDR", "Prec", "Dir", "QFI", "→FAR", "QER", "URR", "SDF"]}
          rows={s.pdrs.map((p) => [
            String(p.pdrId),
            String(p.precedence),
            p.pdiSource === 1 ? "DL" : "UL",
            String(p.qfi),
            String(p.farId),
            p.qerId ? String(p.qerId) : "—",
            p.urrId ? String(p.urrId) : "—",
            p.sdfRules || "—",
          ])}
        />
        <RuleTable
          title="FARs — Forwarding Action Rules"
          head={["FAR", "Action", "Dst iface", "TEID", "Peer"]}
          rows={s.fars.map((f) => [
            String(f.farId),
            ACTION(f.action),
            IFACE[f.dstIface] ?? String(f.dstIface),
            f.teid ? `0x${f.teid.toString(16)}` : "—",
            f.peerAddr || "—",
          ])}
        />
        <RuleTable
          title="QERs — QoS Enforcement Rules"
          head={["QER", "QFI", "Gate UL/DL", "MBR UL/DL", "GBR UL/DL"]}
          rows={s.qers.map((q) => [
            String(q.qerId),
            String(q.qfi),
            `${q.gateUl === 0 ? "open" : "closed"}/${q.gateDl === 0 ? "open" : "closed"}`,
            `${bps(q.mbrUl)}/${bps(q.mbrDl)}`,
            `${bps(q.gbrUl)}/${bps(q.gbrDl)}`,
          ])}
        />
        {s.urrs.length ? (
          <RuleTable
            title="URRs — Usage Reporting Rules"
            head={["URR", "Vol UL", "Vol DL", "Pkt UL", "Pkt DL"]}
            rows={s.urrs.map((u) => [String(u.urrId), bytes(u.volUl), bytes(u.volDl), String(u.pktUl), String(u.pktDl)])}
          />
        ) : null}
      </CardContent>
    </Card>
  );
}

function RuleTable({ title, head, rows }: { title: string; head: string[]; rows: string[][] }) {
  return (
    <div>
      <div className="mb-1 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">{title}</div>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse font-mono text-[11px]">
          <thead>
            <tr className="text-muted-foreground">
              {head.map((h) => (
                <th key={h} className="border-b px-2 py-1 text-left font-normal">
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.length ? (
              rows.map((r, i) => (
                <tr key={i}>
                  {r.map((c, j) => (
                    <td key={j} className="border-b px-2 py-1 align-top">
                      {c}
                    </td>
                  ))}
                </tr>
              ))
            ) : (
              <tr>
                <td className="px-2 py-1 text-muted-foreground" colSpan={head.length}>
                  none
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function Kpi({ icon, label, value }: { icon?: React.ReactNode; label: string; value: number }) {
  return (
    <Card>
      <CardContent className="space-y-1 p-4">
        <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
          {icon}
          {label}
        </div>
        <div className="text-2xl font-semibold tabular-nums">{value}</div>
      </CardContent>
    </Card>
  );
}

function bps(v: number): string {
  if (!v) return "0";
  if (v >= 1e9) return `${(v / 1e9).toFixed(1)}G`;
  if (v >= 1e6) return `${(v / 1e6).toFixed(0)}M`;
  if (v >= 1e3) return `${(v / 1e3).toFixed(0)}k`;
  return String(v);
}
function bytes(v: number): string {
  if (!v) return "0";
  if (v >= 1 << 30) return `${(v / (1 << 30)).toFixed(1)}G`;
  if (v >= 1 << 20) return `${(v / (1 << 20)).toFixed(0)}M`;
  if (v >= 1 << 10) return `${(v / (1 << 10)).toFixed(0)}K`;
  return String(v);
}
