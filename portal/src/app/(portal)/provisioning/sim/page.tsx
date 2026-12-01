"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Download, DatabaseZap, FileKey, Loader2, Trash2, XCircle } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import type { SimProfile } from "@/lib/sim/client";

interface FormState {
  iccid: string;
  imsi: string;
  mcc: string;
  mnc: string;
  k: string;
  opType: "OPC" | "OP";
  opc: string;
  routingIndicator: string;
  protectionScheme: "null" | "A" | "B";
  hnPublicKeyId: string;
  hnPublicKey: string;
  seedDefaultConnectivity: boolean;
}

const empty: FormState = {
  iccid: "8988211000000000001",
  imsi: "001011234560001",
  mcc: "001",
  mnc: "01",
  k: "",
  opType: "OPC",
  opc: "",
  routingIndicator: "0",
  protectionScheme: "null",
  hnPublicKeyId: "0",
  hnPublicKey: "",
  seedDefaultConnectivity: false,
};

const hex32 = (s: string) => /^[0-9A-Fa-f]{32}$/.test(s);

export default function Page() {
  const qc = useQueryClient();
  const [f, setF] = useState<FormState>(empty);
  const [viewing, setViewing] = useState<{ iccid: string; blob: Record<string, unknown> } | null>(null);
  const set = (patch: Partial<FormState>) => setF((s) => ({ ...s, ...patch }));

  const q = useQuery({
    queryKey: ["sim.profiles"],
    queryFn: async () =>
      (await (await fetch("/api/sim/profiles")).json()) as {
        live: boolean;
        canWrite: boolean;
        profiles: SimProfile[];
        error?: string;
      },
  });

  const create = useMutation({
    mutationFn: async () => {
      const res = await fetch("/api/sim/profiles", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          iccid: f.iccid,
          imsi: f.imsi,
          mcc: f.mcc,
          mnc: f.mnc,
          k: f.k,
          opType: f.opType,
          opc: f.opc,
          routingIndicator: f.routingIndicator || undefined,
          protectionScheme: f.protectionScheme,
          hnPublicKeyId: Number(f.hnPublicKeyId) || 0,
          hnPublicKey: f.hnPublicKey || undefined,
          seedDefaultConnectivity: f.seedDefaultConnectivity,
        }),
      });
      const body = (await res.json()) as { profile?: SimProfile; error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body.profile!;
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["sim.profiles"] }),
  });

  const del = useMutation({
    mutationFn: async (iccid: string) => {
      await fetch(`/api/sim/profiles/${encodeURIComponent(iccid)}`, { method: "DELETE" });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["sim.profiles"] }),
  });

  // provision (re-)pushes the SIM's credentials to the UDR as an
  // AuthenticationSubscription — the retry when the auto-push on create
  // could not reach the provisioning-gateway.
  const provision = useMutation({
    mutationFn: async (iccid: string) => {
      const res = await fetch(`/api/sim/profiles/${encodeURIComponent(iccid)}/provision`, { method: "POST" });
      const body = (await res.json()) as { profile?: SimProfile; error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body.profile!;
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["sim.profiles"] }),
  });

  const viewUsim = async (iccid: string) => {
    const body = (await (await fetch(`/api/sim/profiles/${encodeURIComponent(iccid)}?usim=1`)).json()) as {
      usim?: Record<string, unknown>;
    };
    if (body.usim) setViewing({ iccid, blob: body.usim });
  };

  const downloadUsim = () => {
    if (!viewing) return;
    const blob = new Blob([JSON.stringify(viewing.blob, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `usim-${viewing.iccid}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const gbrScheme = f.protectionScheme === "A" || f.protectionScheme === "B";
  const canWrite = q.data?.canWrite ?? false;
  const canSubmit =
    /^\d{18,20}$/.test(f.iccid) &&
    hex32(f.k) &&
    hex32(f.opc) &&
    (!gbrScheme || !!f.hnPublicKey) &&
    (!f.routingIndicator || /^\d{1,4}$/.test(f.routingIndicator));

  return (
    <div className="space-y-6">
      <PageHeader
        title="SIM / eSIM provisioning"
        subtitle="SIM-side personalization — the routing indicator + SUCI calc info + USIM profile a card/eUICC is loaded with (TS 23.003 / 31.102 / 33.501). Distinct from the network-side UDR subscriber record."
      />

      <Card className="border-dashed">
        <CardContent className="p-4 text-xs text-muted-foreground">
          The UDR holds the SUPI; the USIM holds how the UE conceals it into a{" "}
          <span className="font-medium text-foreground">SUCI</span> — the{" "}
          <span className="font-mono">EF_Routing_Indicator</span> (routes to the AUSF/UDM) and{" "}
          <span className="font-mono">EF_SUCI_Calc_Info</span> (protection scheme + home-network public key). This
          surface owns that SIM-side data and renders the USIM personalization blob for the SIM/eUICC feed.{" "}
          <span className="text-foreground">
            On create, the credential half — <span className="font-mono">K → encPermanentKey</span>,{" "}
            <span className="font-mono">OP/OPc → encOpcKey</span> — is pushed to the UDR as the
            subscriber&rsquo;s AuthenticationSubscription (via the provisioning-gateway); the routing indicator and
            SUCI calc info stay SIM-side (no UDR target).
          </span>
        </CardContent>
      </Card>

      {canWrite ? (
        <Card>
          <CardHeader>
            <CardTitle>New SIM profile</CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <Field label="ICCID" hint="18–20 digits (ITU-T E.118)">
              <Input className="font-mono" value={f.iccid} onChange={(e) => set({ iccid: e.target.value.trim() })} />
            </Field>
            <Field label="IMSI" hint="MCC+MNC+MSIN (TS 23.003)">
              <Input className="font-mono" value={f.imsi} onChange={(e) => set({ imsi: e.target.value.trim() })} />
            </Field>
            <div />
            <Field label="MCC">
              <Input className="font-mono" value={f.mcc} onChange={(e) => set({ mcc: e.target.value.trim() })} />
            </Field>
            <Field label="MNC">
              <Input className="font-mono" value={f.mnc} onChange={(e) => set({ mnc: e.target.value.trim() })} />
            </Field>
            <div />
            <Field label="K — subscriber key" hint="32 hex (TS 35.205 §5)">
              <Input className="font-mono" placeholder="465b5ce8b199b49faa5f0a2ee238a6bc" value={f.k} onChange={(e) => set({ k: e.target.value.trim() })} />
            </Field>
            <Field
              label="Operator code"
              hint={f.opType === "OP" ? "OP — OPc derived for the USIM blob (TS 35.206 §4.1)" : "OPc — per-subscriber (TS 35.205 §8.3)"}
            >
              <div className="flex gap-2">
                <select className="h-9 rounded-md border bg-background px-2 text-sm" value={f.opType} onChange={(e) => set({ opType: e.target.value as FormState["opType"] })}>
                  <option value="OPC">OPc</option>
                  <option value="OP">OP</option>
                </select>
                <Input className="font-mono" placeholder="e8ed289deba952e4283b54e88e6183ca" value={f.opc} onChange={(e) => set({ opc: e.target.value.trim() })} />
              </div>
            </Field>
            <div />
            <Field label="Routing indicator" hint="1–4 digits (TS 23.003 §2.10)">
              <Input className="w-24 font-mono" placeholder="0017" value={f.routingIndicator} onChange={(e) => set({ routingIndicator: e.target.value.trim() })} />
            </Field>
            <Field label="Protection scheme" hint="TS 33.501 Annex C">
              <select className="h-9 w-full rounded-md border bg-background px-2 text-sm" value={f.protectionScheme} onChange={(e) => set({ protectionScheme: e.target.value as FormState["protectionScheme"] })}>
                <option value="null">null-scheme</option>
                <option value="A">Profile A (X25519)</option>
                <option value="B">Profile B (secp256r1)</option>
              </select>
            </Field>
            <Field label="HN public-key ID" hint="0–255">
              <Input className="w-24 font-mono" value={f.hnPublicKeyId} onChange={(e) => set({ hnPublicKeyId: e.target.value.trim() })} />
            </Field>
            {gbrScheme ? (
              <div className="md:col-span-3">
                <Field label="Home-network public key" hint="hex — the key the UE conceals the SUPI with (the SIDF holds the private half)">
                  <Input className="font-mono" placeholder="5a8d38864820197c3394b92613b20b91…" value={f.hnPublicKey} onChange={(e) => set({ hnPublicKey: e.target.value.trim() })} />
                </Field>
              </div>
            ) : null}
            <label className="flex items-start gap-2 rounded-md border border-dashed p-3 text-xs md:col-span-3">
              <input
                type="checkbox"
                className="mt-0.5"
                checked={f.seedDefaultConnectivity}
                onChange={(e) => set({ seedDefaultConnectivity: e.target.checked })}
              />
              <span>
                <span className="font-medium text-foreground">Seed default connectivity (test UE)</span> — also write a
                default am-data slice + DNN session to the UDR so this SIM registers end-to-end. Uses the SA tester
                baseline: slice <span className="font-mono">sst 1 / sd 000001</span>, DNN{" "}
                <span className="font-mono">internet</span> @ 5QI 9, AMBR 100/50 Mbps. Leave off for a
                credentials-only push (connectivity from the subscriber form).
              </span>
            </label>
            <div className="flex items-center gap-3 md:col-span-3">
              <Button onClick={() => create.mutate()} disabled={create.isPending || !canSubmit}>
                {create.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
                Create SIM profile
              </Button>
              {create.isSuccess ? (
                <span className="flex items-center gap-1 text-xs text-severity-cleared">
                  <CheckCircle2 className="size-4" /> {create.data.iccid} created
                </span>
              ) : null}
              {create.isError ? (
                <span className="flex items-center gap-1 font-mono text-xs text-severity-critical">
                  <XCircle className="size-4" /> {(create.error as Error).message}
                </span>
              ) : null}
            </div>
          </CardContent>
        </Card>
      ) : null}

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between">
            SIM profiles
            {q.data && !q.data.live ? (
              <Badge variant="warning">sim-provisioning unreachable{q.data.error ? ` — ${q.data.error}` : ""}</Badge>
            ) : null}
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {q.isLoading ? (
            <Skeleton className="h-24" />
          ) : (q.data?.profiles ?? []).length === 0 ? (
            <p className="text-sm text-muted-foreground">No SIM profiles yet.</p>
          ) : (
            (q.data?.profiles ?? []).map((p) => (
              <div key={p.iccid} className="flex flex-wrap items-center gap-2 rounded-md border p-2 text-sm">
                <span className="font-mono">{p.iccid}</span>
                <span className="font-mono text-xs text-muted-foreground">{p.imsi}</span>
                <Badge variant="outline">{p.state}</Badge>
                {p.routingIndicator ? <Badge variant="outline">RI {p.routingIndicator}</Badge> : null}
                <Badge variant={p.protectionScheme === "null" || !p.protectionScheme ? "outline" : "warning"}>
                  scheme {p.protectionScheme || "null"}
                </Badge>
                <span className="text-xs text-muted-foreground">HNPKID {p.hnPublicKeyId}</span>
                {p.udrProvisioned ? (
                  <Badge variant="cleared" title={p.udrProvisionedAt ? `at ${p.udrProvisionedAt}` : undefined}>
                    UDR ✓{p.seedDefaultConnectivity ? " +conn" : ""}
                  </Badge>
                ) : (
                  <Badge variant="warning" title={p.udrError || "credentials not yet pushed to the UDR"}>
                    UDR ✗
                  </Badge>
                )}
                <div className="ml-auto flex items-center gap-1">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={!canWrite || (provision.isPending && provision.variables === p.iccid)}
                    title="Push credentials (K/OPc) to the UDR as the AuthenticationSubscription"
                    onClick={() => provision.mutate(p.iccid)}
                  >
                    {provision.isPending && provision.variables === p.iccid ? (
                      <Loader2 className="size-3.5 animate-spin" />
                    ) : (
                      <DatabaseZap className="size-3.5" />
                    )}{" "}
                    {p.udrProvisioned ? "Re-push UDR" : "Provision UDR"}
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => viewUsim(p.iccid)}>
                    <FileKey className="size-3.5" /> USIM
                  </Button>
                  <Button variant="ghost" size="sm" disabled={!canWrite || del.isPending} onClick={() => del.mutate(p.iccid)}>
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
                {provision.isError && provision.variables === p.iccid ? (
                  <span className="w-full font-mono text-[11px] text-severity-critical">
                    {(provision.error as Error).message}
                  </span>
                ) : null}
                {p.udrError && !(provision.isPending && provision.variables === p.iccid) ? (
                  <span className="w-full font-mono text-[11px] text-muted-foreground">udr: {p.udrError}</span>
                ) : null}
              </div>
            ))
          )}
        </CardContent>
      </Card>

      {viewing ? (
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center justify-between text-sm">
              <span className="font-mono">USIM profile — {viewing.iccid}</span>
              <div className="flex items-center gap-2">
                <Button variant="outline" size="sm" onClick={downloadUsim}>
                  <Download className="size-3.5" /> download
                </Button>
                <Button variant="ghost" size="sm" onClick={() => setViewing(null)}>
                  close
                </Button>
              </div>
            </CardTitle>
          </CardHeader>
          <CardContent>
            <p className="mb-2 text-[11px] text-muted-foreground">
              The SIM/eUICC personalization feed — carries the real K/OPc plus the SUCI-related EFs.
            </p>
            <pre className="max-h-96 overflow-auto rounded-md border bg-muted/40 p-3 font-mono text-[11px]">
              {JSON.stringify(viewing.blob, null, 2)}
            </pre>
          </CardContent>
        </Card>
      ) : null}

      <Link href="/provisioning" className="inline-block text-sm text-muted-foreground hover:underline">
        Back to provisioning
      </Link>
    </div>
  );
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
