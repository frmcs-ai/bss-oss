"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Gauge, Loader2, Pencil, Plus, Receipt, Trash2, XCircle } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ChargingProfilePicker, PlmnSinglePicker, ServicePicker } from "@/components/config/field-widgets";
import type { Dnn, Snssai } from "@/lib/nrm/library";
import { useLibraryQuery } from "@/lib/nrm/use-library";
import type { Nssai, PolicySpec } from "@/lib/provisioning/client";

/**
 * Provision per-subscriber SM Policy Data (TS 29.519) — the PCF's
 * policy-control layer. Each rule binds a service (allowed services on a
 * DNN) to a QoS (authorized GBR) and a charging method (online/offline).
 * This becomes a TMF664 resourceFunction with a `policy` characteristic;
 * the gateway maps it to the UDR's policy-data write. The PCF reads it
 * and folds it into the SmPolicyDecision the SMF compiles into the
 * session's PDR/QER/URR — so this is where an operator declares which
 * services are metered and charged, without ever touching a runtime
 * PFCP rule.
 */

interface RuleRow {
  sst: number;
  sd: string;
  dnn: string;
  allowedServices: string[];
  gbrUplink: string;
  gbrDownlink: string;
  online: boolean;
  offline: boolean;
  chargingProfile: string; // attached charging profile name (sets online/offline)
}

interface CreatedRf {
  id: string;
  href: string;
}

const sliceKey = (sst: number, sd: string) => (sd ? `${sst}-${sd}` : `${sst}`);

const newRule = (): RuleRow => ({
  sst: 1,
  sd: "000001",
  dnn: "internet",
  allowedServices: [],
  gbrUplink: "",
  gbrDownlink: "",
  online: true,
  offline: true,
  chargingProfile: "",
});

// Unique allowed-nssai from the rules' slices (first marked default) —
// the context the gateway validates policy slices against on PATCH.
const deriveNssai = (rules: RuleRow[]): Nssai[] => {
  const seen = new Set<string>();
  const out: Nssai[] = [];
  for (const r of rules) {
    const key = sliceKey(r.sst, r.sd);
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({ sst: r.sst, sd: r.sd || undefined, default: out.length === 0 });
  }
  return out;
};

export default function Page() {
  return (
    <Suspense fallback={null}>
      <PolicyForm />
    </Suspense>
  );
}

function PolicyForm() {
  const qc = useQueryClient();
  const slices = useLibraryQuery<Snssai>("snssai");
  const dnns = useLibraryQuery<Dnn>("dnn");

  const [supi, setSupi] = useState("imsi-001011234560002");
  const [plmn, setPlmn] = useState("00101");
  const [rules, setRules] = useState<RuleRow[]>([
    { ...newRule(), dnn: "mcx", allowedServices: ["mcptt", "mcdata", "mcvideo"], gbrUplink: "5 Mbps", gbrDownlink: "5 Mbps", online: true, offline: false },
  ]);

  // ── Edit mode: re-open a provisioned policy activation (?edit=<rfId>) ─
  const searchParams = useSearchParams();
  const editId = searchParams.get("edit");
  const editQ = useQuery({
    queryKey: ["pv.rf", editId],
    enabled: !!editId,
    queryFn: async () =>
      (await (await fetch(`/api/provisioning/rf/${editId}`)).json()) as {
        supi: string;
        plmn: string;
        policy: PolicySpec[];
        error?: string;
      },
  });
  useEffect(() => {
    const d = editQ.data;
    if (!d || d.error) return;
    setSupi(d.supi || "");
    setPlmn(d.plmn || "");
    if ((d.policy ?? []).length) {
      setRules(
        (d.policy ?? []).map((p) => ({
          sst: p.sst,
          sd: p.sd ?? "",
          dnn: p.dnn,
          allowedServices: p.allowedServices ?? [],
          gbrUplink: p.gbrUplink ?? "",
          gbrDownlink: p.gbrDownlink ?? "",
          online: !!p.online,
          offline: !!p.offline,
          chargingProfile: "",
        })),
      );
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editQ.data]);

  const create = useMutation({
    mutationFn: async () => {
      const policy = rules.map((r) => ({
        sst: r.sst,
        sd: r.sd || undefined,
        dnn: r.dnn,
        allowedServices: r.allowedServices.length ? r.allowedServices : undefined,
        gbrUplink: r.gbrUplink || undefined,
        gbrDownlink: r.gbrDownlink || undefined,
        online: r.online || undefined,
        offline: r.offline || undefined,
      }));
      // Create → policy route (derives nssai); edit → PATCH the RF with the
      // full subscriber-request shape (supi/plmn/allowedNssai/policy).
      const res = await fetch(editId ? `/api/provisioning/rf/${editId}` : "/api/provisioning/policy", {
        method: editId ? "PATCH" : "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(
          editId ? { supi, plmn, allowedNssai: deriveNssai(rules), policy } : { supi, plmn, policy },
        ),
      });
      const body = (await res.json()) as { rf?: CreatedRf; error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body.rf!;
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["pv"] }),
  });

  const gbrPaired = rules.every((r) => !!r.gbrUplink === !!r.gbrDownlink);
  const dnnsOk = rules.every((r) => r.dnn.trim().length > 0);
  const canSubmit = !!supi && !!plmn && rules.length > 0 && gbrPaired && dnnsOk;

  return (
    <div className="space-y-6">
      <PageHeader
        title={editId ? "Edit policy (PCC / SM Policy Data)" : "Provision policy (PCC / SM Policy Data)"}
        subtitle="Per-service QoS + charging control — TMF664 → gateway → UDR policy-data (TS 29.519). The PCF folds it into the SmPolicyDecision the SMF compiles into PDR/QER/URR."
      />

      {editId ? (
        <div className="flex items-center gap-2 rounded-md border border-severity-info/40 bg-severity-info/10 p-3 text-sm">
          <Pencil className="size-4 text-severity-info" />
          <span>
            Editing activation <span className="font-mono">{editId}</span>
            {editQ.isLoading ? " — loading…" : ""}. Saving re-provisions (PATCH) this subscriber&apos;s
            SM Policy Data.
          </span>
        </div>
      ) : null}

      <Card className="border-dashed">
        <CardContent className="space-y-1 p-4 text-xs text-muted-foreground">
          <p>
            You never provision the UPF&apos;s PFCP rules directly. Here you declare the{" "}
            <span className="font-medium text-foreground">policy intent</span> — which services are
            allowed on a DNN, the guaranteed bit-rate authorized for them, and whether their traffic
            is online/offline charged. The PCF reads this per-subscriber SM Policy Data and, together
            with the subscription QoS defaults, hands the SMF a decision it compiles into the
            session&apos;s <span className="font-mono">PDR</span> (classify) /{" "}
            <span className="font-mono">QER</span> (enforce QoS) /{" "}
            <span className="font-mono">URR</span> (meter → charge) set.
          </p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Subscriber</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <Field label="SUPI" hint="imsi-<MCC><MNC><MSIN> — the subscriber the policy attaches to">
            <Input value={supi} onChange={(e) => setSupi(e.target.value)} className="font-mono" />
          </Field>
          <Field label="Serving PLMN" hint="Attach from the library">
            <PlmnSinglePicker value={plmn} onChange={setPlmn} />
          </Field>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between">
            Per-service policy rules
            <Button variant="outline" size="sm" onClick={() => setRules((r) => [...r, newRule()])}>
              <Plus className="size-3.5" /> rule
            </Button>
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          {rules.map((r, i) => (
            <div key={i} className="space-y-3 rounded-md border p-3">
              <div className="flex flex-wrap items-end gap-3">
                <Field label="Slice (S-NSSAI)">
                  <select
                    className="h-9 w-40 rounded-md border bg-background px-2 text-sm"
                    value={sliceKey(r.sst, r.sd)}
                    onChange={(e) => {
                      const s = (slices.data?.items ?? []).find(
                        (x) => sliceKey(x.sst, x.sd ?? "") === e.target.value,
                      );
                      if (s) patchRow(setRules, i, { sst: s.sst, sd: s.sd ?? "" });
                    }}
                  >
                    {(slices.data?.items ?? []).map((s) => (
                      <option key={sliceKey(s.sst, s.sd ?? "")} value={sliceKey(s.sst, s.sd ?? "")}>
                        SST{s.sst}
                        {s.sd ? `/${s.sd}` : ""}
                        {s.label ? ` · ${s.label}` : ""}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field label="DNN">
                  <select
                    className="h-9 w-44 rounded-md border bg-background px-2 text-sm font-mono"
                    value={r.dnn}
                    onChange={(e) => patchRow(setRules, i, { dnn: e.target.value })}
                  >
                    {[r.dnn, ...(dnns.data?.items ?? []).map((d) => d.name)]
                      .filter((v, j, a) => a.indexOf(v) === j)
                      .map((name) => (
                        <option key={name} value={name}>
                          {name}
                        </option>
                      ))}
                  </select>
                </Field>
                <Button
                  variant="ghost"
                  size="sm"
                  className="ml-auto"
                  disabled={rules.length === 1}
                  onClick={() => setRules((rows) => rows.filter((_, j) => j !== i))}
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>

              <Field
                label="Allowed services"
                hint="Attach from the Services building-block library (TS 29.519 allowedServices) — the enablers permitted on this DNN"
              >
                <ServicePicker
                  value={r.allowedServices}
                  onChange={(v) => patchRow(setRules, i, { allowedServices: v })}
                />
              </Field>

              <div className="flex flex-wrap items-end gap-4">
                <Field label="GBR uplink" hint="authorized GBR, optional — set both for a GBR service">
                  <Input
                    className="w-32"
                    placeholder="5 Mbps"
                    value={r.gbrUplink}
                    onChange={(e) => patchRow(setRules, i, { gbrUplink: e.target.value })}
                  />
                </Field>
                <Field label="GBR downlink">
                  <Input
                    className="w-32"
                    placeholder="5 Mbps"
                    value={r.gbrDownlink}
                    onChange={(e) => patchRow(setRules, i, { gbrDownlink: e.target.value })}
                  />
                </Field>
                <Field label="Charging profile" hint="Attach from the library — sets online/offline">
                  <ChargingProfilePicker
                    value={r.chargingProfile}
                    onChange={(p) =>
                      patchRow(setRules, i, {
                        chargingProfile: p?.name ?? "",
                        ...(p
                          ? { online: p.chargingMethod === "online", offline: p.chargingMethod === "offline" }
                          : {}),
                      })
                    }
                  />
                </Field>
                <div className="flex items-center gap-4 pb-2">
                  <label className="flex items-center gap-2 text-sm" title="Online charging — quota / Nchf converged charging (metered in real time)">
                    <input
                      type="checkbox"
                      checked={r.online}
                      onChange={(e) => patchRow(setRules, i, { online: e.target.checked })}
                    />
                    <Gauge className="size-3.5" /> online
                  </label>
                  <label className="flex items-center gap-2 text-sm" title="Offline charging — CDRs">
                    <input
                      type="checkbox"
                      checked={r.offline}
                      onChange={(e) => patchRow(setRules, i, { offline: e.target.checked })}
                    />
                    <Receipt className="size-3.5" /> offline
                  </label>
                </div>
              </div>
            </div>
          ))}
        </CardContent>
      </Card>

      <div className="flex items-center gap-3">
        <Button onClick={() => create.mutate()} disabled={create.isPending || !canSubmit}>
          {create.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
          {editId ? "Save changes" : "Provision policy"}
        </Button>
        {!gbrPaired ? (
          <span className="text-xs text-muted-foreground">GBR uplink/downlink must be set together</span>
        ) : null}
        <Link href="/provisioning" className="text-sm text-muted-foreground hover:underline">
          Back to provisioning
        </Link>
      </div>

      {create.isSuccess ? (
        <div className="flex items-start gap-2 rounded-md border border-severity-cleared/40 bg-severity-cleared/10 p-3 text-sm">
          <CheckCircle2 className="mt-0.5 size-4 text-severity-cleared" />
          <span>
            {editId ? "Updated" : "Provisioned"} <span className="font-mono">{create.data.id}</span> —
            SM Policy Data committed to the UDR (
            <span className="font-mono">PUT policy-data/ues/{supi}/sm-data</span>). The PCF
            will apply it on the next PDU-session establishment; watch the realised rules in{" "}
            <Link href="/noc/sessions" className="underline">
              PDU sessions &amp; PFCP rules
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
  );
}

function patchRow<T>(set: React.Dispatch<React.SetStateAction<T[]>>, i: number, patch: Partial<T>) {
  set((rows) => rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));
}

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1.5">
      <Label className="text-xs">{label}</Label>
      {children}
      {hint ? <p className="text-[11px] text-muted-foreground">{hint}</p> : null}
    </div>
  );
}
