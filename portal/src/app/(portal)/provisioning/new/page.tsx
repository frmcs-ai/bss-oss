"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, ClipboardList, Fingerprint, Layers, Loader2, Pencil, Plus, Trash2, XCircle } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ChargingProfilePicker, PlmnSinglePicker, ServicePicker, SnssaiPicker } from "@/components/config/field-widgets";
import { refKeySnssai, type SnssaiRef } from "@/lib/nrm/library";
import type { Nssai, PolicySpec, SessionSpec } from "@/lib/provisioning/client";

/**
 * Provision a subscriber through the standards path: this form becomes a
 * TMF664 resourceFunction POST to the provisioning-gateway, which maps
 * the characteristics (SID→NRM) into Nudr writes on the live UDR
 * (TS 29.505): am-data, sm-data, smf-selection-subscription-data.
 */

interface SessionRow {
  sst: number;
  sd: string;
  dnn: string;
  sessionAmbrUplink: string;
  sessionAmbrDownlink: string;
  fiveQi: number;
  arpPriority: number;
  arpPreemptCap: "MAY_PREEMPT" | "NOT_PREEMPT";
  arpPreemptVuln: "PREEMPTABLE" | "NOT_PREEMPTABLE";
  chargingCharacteristics: string;
  mps: boolean;
  mcServiceIds: string; // comma-separated MCX identities (TS 23.280 §8)
  allowedServices: string[]; // TS 29.519 allowedServices — attached from the Services library
  chargingProfile: string; // attached charging profile name (sets online/offline)
  online: boolean; // policy charging (from the profile)
  offline: boolean;
}

interface AuthState {
  enabled: boolean;
  method: "5G_AKA" | "EAP_AKA_PRIME" | "EAP_TLS";
  k: string;
  opType: "OPC" | "OP";
  opc: string;
  sqn: string;
  amf: string;
}

interface RfEdit {
  id: string;
  kind: string;
  supi: string;
  plmn: string;
  allowedNssai: Nssai[];
  ueAmbrUplink: string;
  ueAmbrDownlink: string;
  sessions: SessionSpec[];
  policy: PolicySpec[];
  authProvisioned: boolean;
  error?: string;
}

// Logical sections mirror the core's UE views + the 3GPP data model:
// identity/credentials (AuthenticationSubscription) vs subscription
// (am-data slices + sm-data sessions), then a review of what is written.
const SECTIONS = [
  { id: "identity", label: "Identity & SIM", icon: Fingerprint },
  { id: "subscription", label: "Slices & sessions", icon: Layers },
  { id: "review", label: "Review & provision", icon: ClipboardList },
] as const;
type FormTab = (typeof SECTIONS)[number]["id"];

interface CreatedRf {
  id: string;
  href: string;
}

export default function Page() {
  return (
    <Suspense fallback={null}>
      <SubscriberForm />
    </Suspense>
  );
}

function SubscriberForm() {
  const qc = useQueryClient();
  const [tab, setTab] = useState<FormTab>("identity");

  const [supi, setSupi] = useState("imsi-001011234560002");
  const [plmn, setPlmn] = useState("00101");
  const [ueAmbrUplink, setUeAmbrUplink] = useState("1 Gbps");
  const [ueAmbrDownlink, setUeAmbrDownlink] = useState("2 Gbps");
  // Allowed slices are attached from the library as chips; one is default.
  const [slices, setSlices] = useState<SnssaiRef[]>([{ sst: 1, sd: "000001" }]);
  const [defaultKey, setDefaultKey] = useState<string>("1-000001");
  const [sessions, setSessions] = useState<SessionRow[]>([
    {
      sst: 1,
      sd: "000001",
      dnn: "internet",
      sessionAmbrUplink: "100 Mbps",
      sessionAmbrDownlink: "500 Mbps",
      fiveQi: 9,
      arpPriority: 8,
      arpPreemptCap: "NOT_PREEMPT",
      arpPreemptVuln: "NOT_PREEMPTABLE",
      chargingCharacteristics: "",
      mps: false,
      mcServiceIds: "",
      allowedServices: [],
      chargingProfile: "",
      online: false,
      offline: false,
    },
  ]);
  const [auth, setAuth] = useState<AuthState>({
    enabled: true,
    method: "5G_AKA",
    k: "",
    opType: "OPC",
    opc: "",
    sqn: "000000000000",
    amf: "8000",
  });

  // ── Edit mode: re-open a provisioned activation (?edit=<rfId>) ──────
  const searchParams = useSearchParams();
  const editId = searchParams.get("edit");
  const editQ = useQuery({
    queryKey: ["pv.rf", editId],
    enabled: !!editId,
    queryFn: async () => (await (await fetch(`/api/provisioning/rf/${editId}`)).json()) as RfEdit,
  });
  useEffect(() => {
    const d = editQ.data;
    if (!d || d.error) return;
    setSupi(d.supi || "");
    setPlmn(d.plmn || "");
    setUeAmbrUplink(d.ueAmbrUplink || "");
    setUeAmbrDownlink(d.ueAmbrDownlink || "");
    const sl = (d.allowedNssai ?? []).map((n) => (n.sd ? { sst: n.sst, sd: n.sd } : { sst: n.sst }));
    if (sl.length) {
      setSlices(sl);
      const def = (d.allowedNssai ?? []).find((n) => n.default) ?? d.allowedNssai?.[0];
      if (def) setDefaultKey(def.sd ? `${def.sst}-${def.sd}` : `${def.sst}`);
    }
    const pol = d.policy ?? [];
    if ((d.sessions ?? []).length) {
      setSessions(
        (d.sessions ?? []).map((s) => {
          const p = pol.find((x) => x.sst === s.sst && (x.sd ?? "") === (s.sd ?? "") && x.dnn === s.dnn);
          return {
            sst: s.sst,
            sd: s.sd ?? "",
            dnn: s.dnn,
            sessionAmbrUplink: s.sessionAmbrUplink ?? "",
            sessionAmbrDownlink: s.sessionAmbrDownlink ?? "",
            fiveQi: s.fiveQi,
            arpPriority: s.arpPriority,
            arpPreemptCap: s.arpPreemptCap ?? "NOT_PREEMPT",
            arpPreemptVuln: s.arpPreemptVuln ?? "NOT_PREEMPTABLE",
            chargingCharacteristics: s.chargingCharacteristics ?? "",
            mps: !!s.mps,
            mcServiceIds: (s.mcServiceIds ?? []).join(", "),
            allowedServices: p?.allowedServices ?? [],
            chargingProfile: "",
            online: !!p?.online,
            offline: !!p?.offline,
          };
        }),
      );
    }
    // Credentials are write-only (K never reads back). Default auth OFF on
    // edit — leaving it off keeps the existing credentials; re-enable and
    // enter a new K only to change them.
    setAuth((a) => ({ ...a, enabled: false, k: "" }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editQ.data]);

  const create = useMutation({
    mutationFn: async () => {
      const res = await fetch(editId ? `/api/provisioning/rf/${editId}` : "/api/provisioning", {
        method: editId ? "PATCH" : "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          supi,
          plmn,
          ueAmbrUplink: ueAmbrUplink || undefined,
          ueAmbrDownlink: ueAmbrDownlink || undefined,
          allowedNssai: slices.map((s) => ({
            sst: s.sst,
            sd: s.sd || undefined,
            default: refKeySnssai(s) === defaultKey || undefined,
          })),
          sessions: sessions.map((s) => ({
            sst: s.sst,
            sd: s.sd || undefined,
            dnn: s.dnn,
            sessionAmbrUplink: s.sessionAmbrUplink || undefined,
            sessionAmbrDownlink: s.sessionAmbrDownlink || undefined,
            fiveQi: s.fiveQi,
            arpPriority: s.arpPriority,
            arpPreemptCap: s.arpPreemptCap,
            arpPreemptVuln: s.arpPreemptVuln,
            chargingCharacteristics: s.chargingCharacteristics || undefined,
            mps: s.mps || undefined,
            mcServiceIds: s.mcServiceIds
              ? s.mcServiceIds.split(",").map((x) => x.trim()).filter(Boolean)
              : undefined,
          })),
          auth: auth.enabled
            ? {
                authenticationMethod: auth.method,
                k: auth.k,
                opType: auth.opType,
                opc: auth.opc || undefined,
                sqn: auth.sqn || undefined,
                amf: auth.amf || undefined,
              }
            : undefined,
          // Per-session allowed services + charging profile become a policy
          // characteristic — the gateway then writes sm-data (connectivity)
          // AND sm-policy-data (TS 29.519: allowedServices + online/offline)
          // in one activation.
          policy: (() => {
            const rules = sessions
              .filter((s) => s.allowedServices.length || s.chargingProfile)
              .map((s) => ({
                sst: s.sst,
                sd: s.sd || undefined,
                dnn: s.dnn,
                allowedServices: s.allowedServices.length ? s.allowedServices : undefined,
                online: s.online || undefined,
                offline: s.offline || undefined,
              }));
            return rules.length ? rules : undefined;
          })(),
        }),
      });
      const body = (await res.json()) as { rf?: CreatedRf; error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body.rf!;
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["pv"] }),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title={editId ? "Edit subscriber" : "Provision subscriber"}
        subtitle="TMF664 resourceFunction → provisioning-gateway → Nudr writes on the live UDR (TS 29.505)."
      />

      {editId ? (
        <div className="flex items-center gap-2 rounded-md border border-severity-info/40 bg-severity-info/10 p-3 text-sm">
          <Pencil className="size-4 text-severity-info" />
          <span>
            Editing activation <span className="font-mono">{editId}</span>
            {editQ.isLoading ? " — loading…" : ""}. Saving re-provisions (PATCH) the same
            subscriber. Credentials are kept unless you re-enable authentication and enter a new K.
          </span>
        </div>
      ) : null}

      <div className="flex flex-col gap-6 md:flex-row">
        {/* Left-pane section rail (mirrors the core's UE views). */}
        <nav className="flex shrink-0 gap-1 overflow-x-auto md:w-52 md:flex-col">
          {SECTIONS.map((s) => {
            const Icon = s.icon;
            const on = s.id === tab;
            return (
              <button
                key={s.id}
                type="button"
                onClick={() => setTab(s.id)}
                className={
                  "flex items-center gap-2 whitespace-nowrap rounded-md px-3 py-2 text-sm transition-colors " +
                  (on ? "bg-primary/15 font-medium text-foreground" : "text-muted-foreground hover:bg-muted")
                }
              >
                <Icon className="size-4" />
                {s.label}
              </button>
            );
          })}
        </nav>

        <div className="min-w-0 flex-1 space-y-6">
          {tab === "identity" ? (
            <>
      <Card>
        <CardHeader>
          <CardTitle>Identity</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <Field label="SUPI" hint="imsi-<MCC><MNC><MSIN> (TS 23.003)">
            <Input value={supi} onChange={(e) => setSupi(e.target.value)} className="font-mono" />
          </Field>
          <Field label="Serving PLMN" hint="Attach from the library">
            <PlmnSinglePicker value={plmn} onChange={setPlmn} />
          </Field>
          <Field label="UE-AMBR uplink">
            <Input value={ueAmbrUplink} onChange={(e) => setUeAmbrUplink(e.target.value)} />
          </Field>
          <Field label="UE-AMBR downlink">
            <Input value={ueAmbrDownlink} onChange={(e) => setUeAmbrDownlink(e.target.value)} />
          </Field>
          <p className="text-[11px] text-muted-foreground md:col-span-2">
            You provision by <span className="font-medium">SUPI</span>. The <span className="font-medium">SUCI</span>{" "}
            (TS 33.501) is the concealed form the UE derives on the air interface from this SUPI, its routing
            indicator and the home-network public key (both USIM-side); the AUSF/SIDF de-conceals it back to the
            SUPI — so there is no per-subscriber SUCI to store in the UDR.
          </p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between">
            Authentication (5G-AKA credentials)
            <label className="flex items-center gap-2 text-sm font-normal">
              <input
                type="checkbox"
                checked={auth.enabled}
                onChange={(e) => setAuth((a) => ({ ...a, enabled: e.target.checked }))}
              />
              provision credentials
            </label>
          </CardTitle>
        </CardHeader>
        {auth.enabled ? (
          <CardContent className="space-y-4">
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Field label="Method" hint="TS 29.505 §6.1.6.3.5">
                <select
                  className="h-9 w-full rounded-md border bg-background px-3 text-sm"
                  value={auth.method}
                  onChange={(e) =>
                    setAuth((a) => ({ ...a, method: e.target.value as AuthState["method"] }))
                  }
                >
                  <option value="5G_AKA">5G_AKA</option>
                  <option value="EAP_AKA_PRIME">EAP_AKA_PRIME</option>
                  <option value="EAP_TLS">EAP_TLS</option>
                </select>
              </Field>
              <div />
              <Field label="K — subscriber key" hint="32 hex · 128-bit Milenage K (TS 35.205 §5) · write-only, never echoed back">
                <Input
                  className="font-mono"
                  placeholder="465b5ce8b199b49faa5f0a2ee238a6bc"
                  value={auth.k}
                  onChange={(e) => setAuth((a) => ({ ...a, k: e.target.value.trim() }))}
                />
              </Field>
              <Field
                label="Operator code"
                hint={
                  auth.opType === "OP"
                    ? "OP — operator-wide; the gateway derives OPc = AES_K(OP) ⊕ OP (TS 35.206 §4.1)"
                    : "OPc — per-subscriber operator code (TS 35.205 §8.3)"
                }
              >
                <div className="flex gap-2">
                  <select
                    className="h-9 rounded-md border bg-background px-2 text-sm"
                    value={auth.opType}
                    onChange={(e) => setAuth((a) => ({ ...a, opType: e.target.value as AuthState["opType"] }))}
                  >
                    <option value="OPC">OPc</option>
                    <option value="OP">OP</option>
                  </select>
                  <Input
                    className="font-mono"
                    placeholder={
                      auth.opType === "OP" ? "cdc202d5123e20f62b6d676ac72cb318" : "e8ed289deba952e4283b54e88e6183ca"
                    }
                    value={auth.opc}
                    onChange={(e) => setAuth((a) => ({ ...a, opc: e.target.value.trim() }))}
                  />
                </div>
              </Field>
              <Field label="SQN start" hint="12 hex · 48-bit (TS 33.102 §C.1)">
                <Input
                  className="font-mono"
                  value={auth.sqn}
                  onChange={(e) => setAuth((a) => ({ ...a, sqn: e.target.value.trim() }))}
                />
              </Field>
              <Field label="AMF" hint="4 hex (TS 33.102 §6.3.2)">
                <Input
                  className="font-mono"
                  value={auth.amf}
                  onChange={(e) => setAuth((a) => ({ ...a, amf: e.target.value.trim() }))}
                />
              </Field>
            </div>
            <p className="text-[11px] text-muted-foreground">
              Lands via the UDR&apos;s OAM provisioning PUT (3GPP defines auth creation as
              OAM-scope). The UDR/UDM only ever hold OPc — pick <span className="font-mono">OP</span> to
              key in the operator-wide code and let the gateway derive OPc per subscriber. In production
              K/OP(c) arrive pre-encrypted from the SIM vendor feed.
            </p>
          </CardContent>
        ) : null}
      </Card>
            </>
          ) : null}

          {tab === "subscription" ? (
            <>
      <Card>
        <CardHeader>
          <CardTitle>Allowed S-NSSAI</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <SnssaiPicker
            value={slices}
            onChange={(v) => {
              setSlices(v);
              // Keep a valid default: if the current default was detached,
              // fall back to the first attached slice.
              if (v.length && !v.some((s) => refKeySnssai(s) === defaultKey)) {
                setDefaultKey(refKeySnssai(v[0]!));
              }
            }}
          />
          {slices.length ? (
            <div className="flex items-center gap-2 text-sm">
              <span className="text-muted-foreground">Default slice:</span>
              <select
                className="h-8 rounded-md border bg-background px-2 text-sm"
                value={defaultKey}
                onChange={(e) => setDefaultKey(e.target.value)}
              >
                {slices.map((s) => (
                  <option key={refKeySnssai(s)} value={refKeySnssai(s)}>
                    SST{s.sst}
                    {s.sd ? `/${s.sd}` : ""}
                  </option>
                ))}
              </select>
            </div>
          ) : null}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between">
            PDU sessions
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                setSessions((s) => [
                  ...s,
                  {
                    sst: 1,
                    sd: "",
                    dnn: "internet",
                    sessionAmbrUplink: "",
                    sessionAmbrDownlink: "",
                    fiveQi: 9,
                    arpPriority: 8,
                    arpPreemptCap: "NOT_PREEMPT",
                    arpPreemptVuln: "NOT_PREEMPTABLE",
                    chargingCharacteristics: "",
                    mps: false,
                    mcServiceIds: "",
                    allowedServices: [],
                    chargingProfile: "",
                    online: false,
                    offline: false,
                  },
                ])
              }
            >
              <Plus className="size-3.5" /> session
            </Button>
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {sessions.map((s, i) => (
            <div key={i} className="flex flex-wrap items-end gap-3 rounded-md border p-3">
              <Field label="DNN">
                <Input
                  className="w-32 font-mono"
                  value={s.dnn}
                  onChange={(e) => patchRow(setSessions, i, { dnn: e.target.value })}
                />
              </Field>
              <Field label="SST">
                <Input
                  type="number"
                  className="w-20"
                  value={s.sst}
                  onChange={(e) => patchRow(setSessions, i, { sst: Number(e.target.value) })}
                />
              </Field>
              <Field label="SD">
                <Input
                  className="w-28 font-mono"
                  value={s.sd}
                  onChange={(e) => patchRow(setSessions, i, { sd: e.target.value })}
                />
              </Field>
              <Field label="AMBR up">
                <Input
                  className="w-28"
                  value={s.sessionAmbrUplink}
                  onChange={(e) => patchRow(setSessions, i, { sessionAmbrUplink: e.target.value })}
                />
              </Field>
              <Field label="AMBR down">
                <Input
                  className="w-28"
                  value={s.sessionAmbrDownlink}
                  onChange={(e) => patchRow(setSessions, i, { sessionAmbrDownlink: e.target.value })}
                />
              </Field>
              <Field label="5QI">
                <Input
                  type="number"
                  className="w-20"
                  value={s.fiveQi}
                  onChange={(e) => patchRow(setSessions, i, { fiveQi: Number(e.target.value) })}
                />
              </Field>
              <Field label="ARP prio" hint="1..15">
                <Input
                  type="number"
                  className="w-20"
                  value={s.arpPriority}
                  onChange={(e) => patchRow(setSessions, i, { arpPriority: Number(e.target.value) })}
                />
              </Field>
              <Field label="ARP pre-empt cap." hint="TS 29.571 Arp">
                <select
                  className="h-9 rounded-md border bg-background px-2 text-sm"
                  value={s.arpPreemptCap}
                  onChange={(e) =>
                    patchRow(setSessions, i, {
                      arpPreemptCap: e.target.value as SessionRow["arpPreemptCap"],
                    })
                  }
                >
                  <option value="NOT_PREEMPT">NOT_PREEMPT</option>
                  <option value="MAY_PREEMPT">MAY_PREEMPT</option>
                </select>
              </Field>
              <Field label="ARP vulnerability">
                <select
                  className="h-9 rounded-md border bg-background px-2 text-sm"
                  value={s.arpPreemptVuln}
                  onChange={(e) =>
                    patchRow(setSessions, i, {
                      arpPreemptVuln: e.target.value as SessionRow["arpPreemptVuln"],
                    })
                  }
                >
                  <option value="NOT_PREEMPTABLE">NOT_PREEMPTABLE</option>
                  <option value="PREEMPTABLE">PREEMPTABLE</option>
                </select>
              </Field>
              <Field label="Charging chars" hint="4 hex, optional">
                <Input
                  className="w-24 font-mono"
                  value={s.chargingCharacteristics}
                  onChange={(e) =>
                    patchRow(setSessions, i, { chargingCharacteristics: e.target.value.trim() })
                  }
                />
              </Field>
              <label className="flex items-center gap-2 pb-2 text-sm" title="Multimedia Priority Service (TS 23.501 §5.16.6)">
                <input
                  type="checkbox"
                  checked={s.mps}
                  onChange={(e) => patchRow(setSessions, i, { mps: e.target.checked })}
                />
                MPS
              </label>
              <Button
                variant="ghost"
                size="sm"
                className="ml-auto"
                disabled={sessions.length === 1}
                onClick={() => setSessions((rows) => rows.filter((_, j) => j !== i))}
              >
                <Trash2 className="size-3.5" />
              </Button>
              {/* FRMCS service enabler: MCX identities (TS 23.280 §8) →
                  sm-data missionCritical.mcServiceIds. FRMCS rides on MCX
                  (TS 23.289). */}
              <div className="w-full">
                <Field label="MC service IDs (FRMCS / MCX enabler)" hint="MCPTT/MCData/MCVideo identities, comma-separated (TS 23.280 §8)">
                  <Input
                    className="font-mono"
                    placeholder="mcptt-loco-4021@frmcs, mcdata-loco-4021@frmcs"
                    value={s.mcServiceIds}
                    onChange={(e) => patchRow(setSessions, i, { mcServiceIds: e.target.value })}
                  />
                </Field>
              </div>
              {/* Allowed services on this DNN (TS 29.519 allowedServices) →
                  provisioned as sm-policy-data alongside the session. */}
              <div className="w-full">
                <Field
                  label="Allowed services on this DNN"
                  hint="Attach from the Services library — provisioned as SM Policy Data (TS 29.519). Optional."
                >
                  <ServicePicker
                    value={s.allowedServices}
                    onChange={(v) => patchRow(setSessions, i, { allowedServices: v })}
                  />
                </Field>
              </div>
              {/* Charging profile → sets the policy rule's online/offline
                  charging for this DNN (TS 32.255). */}
              <div className="w-full">
                <Field label="Charging profile" hint="Attach from the library — sets online/offline charging on the DNN's policy. Optional.">
                  <ChargingProfilePicker
                    value={s.chargingProfile}
                    onChange={(p) =>
                      patchRow(setSessions, i, {
                        chargingProfile: p?.name ?? "",
                        online: p ? p.chargingMethod === "online" : false,
                        offline: p ? p.chargingMethod === "offline" : false,
                      })
                    }
                  />
                </Field>
              </div>
            </div>
          ))}
        </CardContent>
      </Card>
            </>
          ) : null}

          {tab === "review" ? (
            <Card>
              <CardHeader>
                <CardTitle>Review</CardTitle>
              </CardHeader>
              <CardContent className="space-y-3 text-sm">
                <p className="text-xs text-muted-foreground">
                  What this activation writes to the live UDR (TS 29.505 / 29.519):
                </p>
                <dl className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  <ReviewRow k="SUPI" v={supi || "—"} mono />
                  <ReviewRow k="Serving PLMN" v={plmn || "—"} mono />
                  <ReviewRow k="UE-AMBR (am-data)" v={`${ueAmbrUplink || "—"} ↑ / ${ueAmbrDownlink || "—"} ↓`} />
                  <ReviewRow k="Authentication" v={auth.enabled ? `${auth.method} — K ${/^[0-9A-Fa-f]{32}$/.test(auth.k) ? "set" : "missing"}` : "unchanged"} />
                  <ReviewRow k="Allowed slices (am-data)" v={slices.map((s) => `SST${s.sst}${s.sd ? `/${s.sd}` : ""}`).join(", ") || "—"} />
                  <ReviewRow k="PDU sessions (sm-data)" v={sessions.map((s) => `${s.dnn}@SST${s.sst} 5QI${s.fiveQi}`).join(", ") || "—"} />
                  <ReviewRow
                    k="Policy rules (sm-policy-data)"
                    v={String(sessions.filter((s) => s.allowedServices.length || s.chargingProfile).length)}
                  />
                </dl>
                <div className="rounded-md border border-dashed p-2 font-mono text-[11px] text-muted-foreground">
                  Nudr writes:{" "}
                  {[
                    auth.enabled ? "authentication-subscription" : null,
                    "am-data",
                    "sm-data",
                    "smf-selection",
                    sessions.some((s) => s.allowedServices.length || s.chargingProfile) ? "sm-policy-data" : null,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </div>
              </CardContent>
            </Card>
          ) : null}

      <div className="flex flex-wrap items-center gap-3">
        {tab !== "review" ? (
          <Button
            variant="outline"
            size="sm"
            onClick={() => setTab(tab === "identity" ? "subscription" : "review")}
          >
            Next →
          </Button>
        ) : null}
        <Button
          onClick={() => create.mutate()}
          disabled={create.isPending || !supi || !plmn || (auth.enabled && !/^[0-9A-Fa-f]{32}$/.test(auth.k))}
        >
          {create.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
          {editId ? "Save changes" : "Provision"}
        </Button>
        {auth.enabled && !/^[0-9A-Fa-f]{32}$/.test(auth.k) ? (
          <span className="text-xs text-muted-foreground">K must be 32 hex chars to provision credentials</span>
        ) : null}
        <Link href="/provisioning" className="text-sm text-muted-foreground hover:underline">
          Back to provisioning
        </Link>
      </div>

      {create.isSuccess ? (
        <div className="flex items-center gap-2 rounded-md border border-severity-cleared/40 bg-severity-cleared/10 p-3 text-sm">
          <CheckCircle2 className="size-4 text-severity-cleared" />
          <span>
            {editId ? "Updated" : "Activated"} <span className="font-mono">{create.data.id}</span> —
            Nudr writes committed to the UDR. See{" "}
            <Link href="/provisioning/activations" className="underline">
              activations
            </Link>
            .
          </span>
        </div>
      ) : null}
      {create.isError ? (
        <div className="flex items-center gap-2 rounded-md border border-severity-critical/40 bg-severity-critical/10 p-3 text-sm">
          <XCircle className="size-4 text-severity-critical" />
          <span className="font-mono text-xs">{(create.error as Error).message}</span>
        </div>
      ) : null}
        </div>
      </div>
    </div>
  );
}

function patchRow<T>(set: React.Dispatch<React.SetStateAction<T[]>>, i: number, patch: Partial<T>) {
  set((rows) => rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));
}

function ReviewRow({ k, v, mono }: { k: string; v: string; mono?: boolean }) {
  return (
    <div className="flex flex-col rounded-md border p-2">
      <span className="text-[10px] uppercase tracking-wide text-muted-foreground">{k}</span>
      <span className={mono ? "font-mono" : ""}>{v}</span>
    </div>
  );
}

function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-1.5">
      <Label className="text-xs">{label}</Label>
      {children}
      {hint ? <p className="text-[11px] text-muted-foreground">{hint}</p> : null}
    </div>
  );
}
