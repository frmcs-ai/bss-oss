"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowLeft, CircleDollarSign, Globe, Layers, MapPin, Network, Radio, Route } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Badge } from "@/components/ui/badge";
import { LibraryCard, type LibraryCardConfig } from "@/components/config/library-card";
import {
  ACCESS_TYPES,
  CHARGING_METHODS,
  FINAL_UNIT_ACTIONS,
  PDU_SESSION_TYPES,
  RESOURCE_TYPES,
  SERVICE_CATEGORIES,
  SLICE_TYPES,
  URSP_MATCH_TYPES,
  type ChargingProfile,
  type Dnn,
  type Plmn,
  type Service,
  type Snssai,
  type Tac,
  type UrspRule,
} from "@/lib/nrm/library";

const opts = (arr: readonly string[]) => arr.map((v) => ({ value: v, label: v }));
const kbps = (v?: number) => (!v ? "0" : v >= 1000 ? `${v / 1000}M` : `${v}k`);

// ── Per-kind card schemas ────────────────────────────────────────────
const PLMN_CFG: LibraryCardConfig<Plmn> = {
  kind: "plmn",
  title: "PLMNs",
  icon: Globe,
  addLabel: "add PLMN",
  fields: [
    { key: "mcc", label: "MCC", type: "text", placeholder: "001", mono: true, width: "w-16" },
    { key: "mnc", label: "MNC", type: "text", placeholder: "01", mono: true, width: "w-16" },
    { key: "label", label: "Label", type: "text", placeholder: "Home network", width: "w-40", trim: false },
  ],
  empty: { mcc: "", mnc: "", label: "" },
  toForm: (p) => ({ mcc: p.mcc, mnc: p.mnc, label: p.label ?? "" }),
  toBody: (f) => ({ mcc: f.mcc, mnc: f.mnc, label: f.label }),
  valid: (f) => /^\d{3}$/.test(String(f.mcc)) && /^\d{2,3}$/.test(String(f.mnc)),
  renderRow: (p) => (
    <>
      <span className="font-mono">
        {p.mcc}/{p.mnc}
      </span>
      {p.label ? <span className="text-muted-foreground">{p.label}</span> : null}
    </>
  ),
};

const SNSSAI_CFG: LibraryCardConfig<Snssai> = {
  kind: "snssai",
  title: "Slices (S-NSSAI)",
  icon: Layers,
  addLabel: "add slice",
  fields: [
    { key: "sst", label: "Type / SST", type: "select", options: SLICE_TYPES.map((t) => ({ value: String(t.sst), label: `${t.name} (SST ${t.sst})` })) },
    { key: "sd", label: "SD", type: "text", placeholder: "000001", mono: true, width: "w-24" },
    { key: "label", label: "Label", type: "text", placeholder: "Mission-critical", width: "w-40", trim: false },
  ],
  empty: { sst: "1", sd: "", label: "" },
  toForm: (s) => ({ sst: String(s.sst), sd: s.sd ?? "", label: s.label ?? "" }),
  toBody: (f) => {
    const sstN = Number(f.sst);
    return { sst: sstN, sd: String(f.sd) || undefined, label: f.label, sliceType: SLICE_TYPES.find((t) => t.sst === sstN)?.name };
  },
  valid: (f) => !f.sd || /^[0-9A-Fa-f]{6}$/.test(String(f.sd)),
  renderRow: (s) => (
    <>
      <span className="font-mono">
        SST{s.sst}
        {s.sd ? `/${s.sd}` : ""}
      </span>
      {s.sliceType ? <Badge variant="outline">{s.sliceType}</Badge> : null}
      {s.label ? <span className="text-muted-foreground">{s.label}</span> : null}
    </>
  ),
};

const TAC_CFG: LibraryCardConfig<Tac> = {
  kind: "tac",
  title: "Tracking Area Codes",
  icon: MapPin,
  addLabel: "add TAC",
  fields: [
    { key: "code", label: "Code (6 hex)", type: "text", placeholder: "000001", mono: true, width: "w-24" },
    { key: "label", label: "Label", type: "text", placeholder: "Downtown", width: "w-32", trim: false },
    { key: "area", label: "Area", type: "text", placeholder: "City Center", width: "w-32", trim: false },
  ],
  empty: { code: "", label: "", area: "" },
  toForm: (t) => ({ code: t.code, label: t.label ?? "", area: t.area ?? "" }),
  toBody: (f) => ({ code: f.code, label: f.label, area: f.area }),
  valid: (f) => /^[0-9A-Fa-f]{6}$/.test(String(f.code)),
  renderRow: (t) => (
    <>
      <span className="font-mono">{t.code}</span>
      {t.label ? <span className="text-muted-foreground">{t.label}</span> : null}
      {t.area ? <Badge variant="outline">{t.area}</Badge> : null}
    </>
  ),
};

const DNN_CFG: LibraryCardConfig<Dnn> = {
  kind: "dnn",
  title: "DNNs / APNs",
  icon: Network,
  addLabel: "add DNN",
  fields: [
    { key: "name", label: "Name", type: "text", placeholder: "internet", mono: true },
    { key: "ipv4Pool", label: "IPv4 pool", type: "text", placeholder: "10.45.0.0/16", mono: true, width: "w-36" },
    { key: "dns", label: "DNS", type: "text", placeholder: "8.8.8.8", mono: true },
  ],
  empty: { name: "", ipv4Pool: "", dns: "", label: "" },
  toForm: (d) => ({ name: d.name, ipv4Pool: d.ipv4Pool ?? "", dns: d.dns ?? "", label: d.label ?? "" }),
  toBody: (f) => ({ name: f.name, label: f.label, ipv4Pool: f.ipv4Pool, dns: f.dns }),
  valid: (f) => /^[A-Za-z0-9._-]{1,63}$/.test(String(f.name)),
  renderRow: (d) => (
    <>
      <span className="font-mono">{d.name}</span>
      {d.label ? <span className="text-muted-foreground">{d.label}</span> : null}
      {d.ipv4Pool ? <Badge variant="outline">{d.ipv4Pool}</Badge> : null}
    </>
  ),
};

const SERVICE_CFG: LibraryCardConfig<Service> = {
  kind: "service",
  title: "Services (FRMCS / MCX enablers)",
  icon: Radio,
  addLabel: "add service",
  wide: true,
  blurb: (
    <>
      Attached in policy rules as TS 29.519 <span className="font-mono">allowedServices</span>. Each carries its
      standardized 5QI QoS (TS 23.501 Table 5.7.4-1) — 5QI, resource type and GBR/MBR throughput — mirroring the
      core&apos;s PCC service catalog, so the definition matches what the SMF/PCF enforce.
    </>
  ),
  fields: [
    { key: "name", label: "Name", type: "text", placeholder: "mcptt", mono: true, width: "w-24" },
    { key: "category", label: "Category", type: "select", options: opts(SERVICE_CATEGORIES) },
    { key: "fiveQi", label: "5QI", type: "text", placeholder: "65", mono: true, width: "w-16" },
    { key: "resourceType", label: "Resource", type: "select", options: opts(RESOURCE_TYPES) },
    { key: "gbrDl", label: "GBR DL kbps", type: "text", placeholder: "24", mono: true, width: "w-16", disabled: (f) => f.resourceType !== "GBR" },
    { key: "gbrUl", label: "GBR UL kbps", type: "text", placeholder: "24", mono: true, width: "w-16", disabled: (f) => f.resourceType !== "GBR" },
    { key: "mbrDl", label: "MBR DL kbps", type: "text", placeholder: "64", mono: true, width: "w-16", disabled: (f) => f.resourceType !== "GBR" },
    { key: "mbrUl", label: "MBR UL kbps", type: "text", placeholder: "64", mono: true, width: "w-16", disabled: (f) => f.resourceType !== "GBR" },
    { key: "label", label: "Label", type: "text", placeholder: "MCPTT — push-to-talk", width: "w-36", trim: false },
  ],
  empty: { name: "", label: "", category: SERVICE_CATEGORIES[0] ?? "MCX", fiveQi: "", resourceType: RESOURCE_TYPES[0] ?? "GBR", gbrDl: "", gbrUl: "", mbrDl: "", mbrUl: "" },
  toForm: (s) => ({
    name: s.name,
    label: s.label ?? "",
    category: s.category || "MCX",
    fiveQi: s.fiveQi ? String(s.fiveQi) : "",
    resourceType: s.resourceType || "GBR",
    gbrDl: s.gbrDlKbps ? String(s.gbrDlKbps) : "",
    gbrUl: s.gbrUlKbps ? String(s.gbrUlKbps) : "",
    mbrDl: s.mbrDlKbps ? String(s.mbrDlKbps) : "",
    mbrUl: s.mbrUlKbps ? String(s.mbrUlKbps) : "",
  }),
  toBody: (f) => {
    const gbr = f.resourceType === "GBR";
    return {
      name: f.name,
      label: f.label,
      category: f.category,
      fiveQi: f.fiveQi,
      resourceType: f.resourceType,
      gbrDlKbps: gbr ? f.gbrDl : "",
      gbrUlKbps: gbr ? f.gbrUl : "",
      mbrDlKbps: gbr ? f.mbrDl : "",
      mbrUlKbps: gbr ? f.mbrUl : "",
    };
  },
  valid: (f) => /^[A-Za-z0-9._-]{1,63}$/.test(String(f.name)),
  renderRow: (s) => (
    <>
      <span className="font-mono">{s.name}</span>
      {s.category ? <Badge variant="outline">{s.category}</Badge> : null}
      {s.fiveQi ? <Badge variant="outline">5QI {s.fiveQi}</Badge> : null}
      {s.resourceType ? <Badge variant={s.resourceType === "GBR" ? "warning" : "outline"}>{s.resourceType}</Badge> : null}
      {s.gbrDlKbps || s.gbrUlKbps ? (
        <span className="font-mono text-xs text-muted-foreground">
          GBR {kbps(s.gbrDlKbps)}↓/{kbps(s.gbrUlKbps)}↑
        </span>
      ) : null}
      {s.mbrDlKbps || s.mbrUlKbps ? (
        <span className="font-mono text-xs text-muted-foreground">
          MBR {kbps(s.mbrDlKbps)}↓/{kbps(s.mbrUlKbps)}↑
        </span>
      ) : null}
      {s.label ? <span className="text-muted-foreground">{s.label}</span> : null}
    </>
  ),
};

const CHARGING_CFG: LibraryCardConfig<ChargingProfile> = {
  kind: "charging",
  title: "Charging profiles",
  icon: CircleDollarSign,
  addLabel: "add profile",
  wide: true,
  blurb: (
    <>
      Rating group + charging method + quotas (TS 32.255 / 32.290 CHF). The rating group is the charging key a PCC rule
      references; online charging meters against a quota, offline emits CDRs.
    </>
  ),
  fields: [
    { key: "name", label: "Name", type: "text", placeholder: "mcx_online", mono: true },
    { key: "chargingMethod", label: "Method", type: "select", options: opts(CHARGING_METHODS) },
    { key: "ratingGroup", label: "Rating group", type: "text", placeholder: "100", mono: true, width: "w-24" },
    { key: "measVolume", label: "vol", type: "checkbox" },
    { key: "measDuration", label: "time", type: "checkbox" },
    { key: "volQuotaMb", label: "Vol quota MB", type: "text", placeholder: "1024", mono: true, width: "w-20" },
    { key: "timeQuotaMin", label: "Time quota min", type: "text", placeholder: "60", mono: true, width: "w-20" },
    { key: "finalUnitAction", label: "Final unit action", type: "select", options: FINAL_UNIT_ACTIONS.map((a) => ({ value: a, label: a || "—" })) },
    { key: "redirectUrl", label: "Redirect URL", type: "text", placeholder: "http://portal.local/topup", mono: true, width: "w-40", hidden: (f) => f.finalUnitAction !== "redirect" },
  ],
  empty: {
    name: "",
    chargingMethod: CHARGING_METHODS[0] ?? "online",
    ratingGroup: "",
    measVolume: true,
    measDuration: false,
    volQuotaMb: "",
    timeQuotaMin: "",
    finalUnitAction: FINAL_UNIT_ACTIONS[0] ?? "",
    redirectUrl: "",
  },
  toForm: (c) => ({
    name: c.name,
    chargingMethod: c.chargingMethod || "online",
    ratingGroup: c.ratingGroup ? String(c.ratingGroup) : "",
    measVolume: !!c.measVolume,
    measDuration: !!c.measDuration,
    volQuotaMb: c.volQuotaMb ? String(c.volQuotaMb) : "",
    timeQuotaMin: c.timeQuotaMin ? String(c.timeQuotaMin) : "",
    finalUnitAction: c.finalUnitAction || "",
    redirectUrl: c.redirectUrl ?? "",
  }),
  toBody: (f) => ({
    name: f.name,
    chargingMethod: f.chargingMethod,
    ratingGroup: f.ratingGroup,
    measVolume: f.measVolume,
    measDuration: f.measDuration,
    volQuotaMb: f.volQuotaMb,
    timeQuotaMin: f.timeQuotaMin,
    finalUnitAction: f.finalUnitAction,
    redirectUrl: f.finalUnitAction === "redirect" ? f.redirectUrl : "",
  }),
  valid: (f) => /^[A-Za-z0-9_]{1,63}$/.test(String(f.name)),
  renderRow: (c) => (
    <>
      <span className="font-mono">{c.name}</span>
      {c.chargingMethod ? <Badge variant={c.chargingMethod === "online" ? "warning" : "outline"}>{c.chargingMethod}</Badge> : null}
      {c.ratingGroup ? <Badge variant="outline">RG {c.ratingGroup}</Badge> : null}
      <span className="text-xs text-muted-foreground">
        {[c.measVolume ? "vol" : "", c.measDuration ? "time" : ""].filter(Boolean).join("+") || "—"}
        {c.volQuotaMb ? ` · ${c.volQuotaMb}MB` : ""}
        {c.timeQuotaMin ? ` · ${c.timeQuotaMin}min` : ""}
        {c.finalUnitAction ? ` · ${c.finalUnitAction}` : ""}
      </span>
    </>
  ),
};

const URSP_CFG: LibraryCardConfig<UrspRule> = {
  kind: "ursp",
  title: "URSP rules (traffic steering)",
  icon: Route,
  addLabel: "add rule",
  wide: true,
  blurb: (
    <>
      UE Route Selection Policy (TS 23.503 §6.6): a traffic descriptor (app / DNN / FQDN …) → a route selection
      descriptor (slice + DNN). Steers matching traffic onto the right slice; lower precedence is evaluated first.
    </>
  ),
  fields: [
    { key: "name", label: "Name", type: "text", placeholder: "mcx-to-mc-slice", mono: true, width: "w-32" },
    { key: "precedence", label: "Prec", type: "text", placeholder: "10", mono: true, width: "w-16" },
    { key: "trafficType", label: "Match", type: "select", options: opts(URSP_MATCH_TYPES) },
    { key: "trafficValue", label: "Value", type: "text", placeholder: "mcptt", mono: true },
    { key: "sst", label: "→ SST", type: "text", placeholder: "1", mono: true, width: "w-16" },
    { key: "sd", label: "SD", type: "text", placeholder: "000001", mono: true, width: "w-24" },
    { key: "dnn", label: "DNN", type: "text", placeholder: "mcx", mono: true, width: "w-24" },
    { key: "pduSessionType", label: "PDU type", type: "select", options: opts(PDU_SESSION_TYPES) },
    { key: "accessType", label: "Access", type: "select", options: opts(ACCESS_TYPES) },
  ],
  empty: { name: "", precedence: "", trafficType: URSP_MATCH_TYPES[0] ?? "app_id", trafficValue: "", sst: "", sd: "", dnn: "", pduSessionType: PDU_SESSION_TYPES[2] ?? "IPv4v6", accessType: ACCESS_TYPES[0] ?? "any" },
  toForm: (u) => ({
    name: u.name,
    precedence: u.precedence != null ? String(u.precedence) : "",
    trafficType: u.trafficType || "app_id",
    trafficValue: u.trafficValue ?? "",
    sst: u.sst != null ? String(u.sst) : "",
    sd: u.sd ?? "",
    dnn: u.dnn ?? "",
    pduSessionType: u.pduSessionType || "IPv4v6",
    accessType: u.accessType || "any",
  }),
  toBody: (f) => ({
    name: f.name,
    precedence: f.precedence,
    trafficType: f.trafficType,
    trafficValue: f.trafficValue,
    sst: f.sst,
    sd: f.sd,
    dnn: f.dnn,
    pduSessionType: f.pduSessionType,
    accessType: f.accessType,
  }),
  valid: (f) => /^[A-Za-z0-9._-]{1,63}$/.test(String(f.name)) && !!f.trafficValue,
  renderRow: (u) => (
    <>
      <span className="font-mono">{u.name}</span>
      {u.precedence != null ? <Badge variant="outline">prec {u.precedence}</Badge> : null}
      <span className="font-mono text-xs text-muted-foreground">
        {u.trafficType}={u.trafficValue}
        {" → "}
        {u.sst != null ? `SST${u.sst}${u.sd ? `/${u.sd}` : ""}` : ""}
        {u.dnn ? ` @ ${u.dnn}` : ""}
        {u.pduSessionType ? ` ${u.pduSessionType}` : ""}
        {u.accessType && u.accessType !== "any" ? ` ${u.accessType}` : ""}
      </span>
    </>
  ),
};

// ── Logical divisions (mirror the core's OAM GUI grouping) ───────────
const DIVISIONS = [
  { id: "network", label: "Network", icon: Globe, blurb: "PLMNs, tracking areas and DNNs — the network identifiers." },
  { id: "slicing", label: "Slicing", icon: Layers, blurb: "Network slices (S-NSSAI) and their slice types." },
  { id: "services", label: "Services", icon: Radio, blurb: "Per-service QoS definitions (FRMCS / MCX enablers)." },
  { id: "charging", label: "Charging", icon: CircleDollarSign, blurb: "Charging profiles — rating group, method and quotas (TS 32.255)." },
  { id: "traffic", label: "Traffic", icon: Route, blurb: "URSP rules — steer app/DNN traffic onto a slice (TS 23.503 §6.6)." },
] as const;

type Division = (typeof DIVISIONS)[number]["id"];

export default function Page() {
  const [active, setActive] = useState<Division>("network");
  const current = DIVISIONS.find((d) => d.id === active) ?? DIVISIONS[0]!;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Building blocks"
        subtitle="Define the reusable primitives once, then attach them to any NF, subscriber or policy with a click. No JSON — persisted in the Provisioning MnS, organised by logical division."
      />
      <Link href="/config" className="flex w-fit items-center gap-1 text-sm text-muted-foreground hover:underline">
        <ArrowLeft className="size-3.5" /> All configuration
      </Link>

      <div className="flex flex-col gap-6 md:flex-row">
        {/* Left-pane division rail (mirrors the core OAM GUI). */}
        <nav className="flex shrink-0 gap-1 overflow-x-auto md:w-48 md:flex-col">
          {DIVISIONS.map((d) => {
            const Icon = d.icon;
            const on = d.id === active;
            return (
              <button
                key={d.id}
                type="button"
                onClick={() => setActive(d.id)}
                className={
                  "flex items-center gap-2 whitespace-nowrap rounded-md px-3 py-2 text-sm transition-colors " +
                  (on ? "bg-primary/15 font-medium text-foreground" : "text-muted-foreground hover:bg-muted")
                }
              >
                <Icon className="size-4" />
                {d.label}
              </button>
            );
          })}
        </nav>

        <div className="min-w-0 flex-1 space-y-4">
          <p className="text-sm text-muted-foreground">{current.blurb}</p>
          <div className="grid gap-6 lg:grid-cols-2">
            {active === "network" ? (
              <>
                <LibraryCard config={PLMN_CFG} />
                <LibraryCard config={TAC_CFG} />
                <LibraryCard config={DNN_CFG} />
              </>
            ) : null}
            {active === "slicing" ? <LibraryCard config={SNSSAI_CFG} /> : null}
            {active === "services" ? <LibraryCard config={SERVICE_CFG} /> : null}
            {active === "charging" ? <LibraryCard config={CHARGING_CFG} /> : null}
            {active === "traffic" ? <LibraryCard config={URSP_CFG} /> : null}
          </div>
        </div>
      </div>
    </div>
  );
}
