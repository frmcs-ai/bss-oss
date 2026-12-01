"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation } from "@tanstack/react-query";
import { CheckCircle2, Layers, Loader2, Users, XCircle } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { PlmnSinglePicker, SnssaiPicker } from "@/components/config/field-widgets";
import { refKeySnssai, type SnssaiRef } from "@/lib/nrm/library";

interface BulkResult {
  total: number;
  succeeded: number;
  failed: number;
  results: { supi: string; ok: boolean; rf?: string; error?: string }[];
}

export default function Page() {
  const [plmn, setPlmn] = useState("00101");
  const [slices, setSlices] = useState<SnssaiRef[]>([{ sst: 1, sd: "000001" }]);
  const [defaultKey, setDefaultKey] = useState("1-000001");
  const [dnn, setDnn] = useState("internet");
  const [ueAmbrUplink, setUeAmbrUplink] = useState("1 Gbps");
  const [ueAmbrDownlink, setUeAmbrDownlink] = useState("2 Gbps");

  const [imsiStart, setImsiStart] = useState("imsi-001011234560010");
  const [count, setCount] = useState(20);

  const [authMode, setAuthMode] = useState<"derive" | "fixed" | "none">("derive");
  const [kdfVersion, setKdfVersion] = useState("v1");
  const [k, setK] = useState("");
  const [opc, setOpc] = useState("");

  const run = useMutation({
    mutationFn: async () => {
      const res = await fetch("/api/provisioning/bulk", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          imsiStart,
          count,
          template: {
            plmn,
            ueAmbrUplink: ueAmbrUplink || undefined,
            ueAmbrDownlink: ueAmbrDownlink || undefined,
            allowedNssai: slices.map((s) => ({
              sst: s.sst,
              sd: s.sd,
              default: refKeySnssai(s) === defaultKey || undefined,
            })),
            sessions: slices
              .filter((s) => refKeySnssai(s) === defaultKey)
              .map((s) => ({ sst: s.sst, sd: s.sd, dnn, fiveQi: 9, arpPriority: 8 })),
          },
          auth:
            authMode === "none"
              ? { mode: "none" }
              : authMode === "derive"
                ? { mode: "derive", method: "5G_AKA", kdfVersion, amf: "8000" }
                : { mode: "fixed", method: "5G_AKA", k, opc, amf: "8000" },
        }),
      });
      const body = (await res.json()) as BulkResult & { error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body;
    },
  });

  const okToRun =
    count >= 1 &&
    count <= 500 &&
    /^imsi-\d{6,20}$/.test(imsiStart) &&
    slices.length > 0 &&
    (authMode !== "fixed" || (/^[0-9A-Fa-f]{32}$/.test(k) && (!opc || /^[0-9A-Fa-f]{32}$/.test(opc))));

  return (
    <div className="space-y-6">
      <PageHeader
        title="Bulk provision subscribers"
        subtitle="Clone a template across an IMSI range → batch to the UDR (TMF664 → Nudr). Credentials derived per-IMSI, matching the SA tester."
      />
      <Link href="/provisioning" className="w-fit text-sm text-muted-foreground hover:underline">
        ← Back to provisioning
      </Link>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Layers className="size-4" /> Template
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-1.5">
            <Label className="text-xs">Serving PLMN</Label>
            <PlmnSinglePicker value={plmn} onChange={setPlmn} />
          </div>
          <div className="space-y-1.5">
            <Label className="text-xs">Allowed slices</Label>
            <SnssaiPicker
              value={slices}
              onChange={(v) => {
                setSlices(v);
                if (v.length && !v.some((s) => refKeySnssai(s) === defaultKey)) setDefaultKey(refKeySnssai(v[0]!));
              }}
            />
            {slices.length ? (
              <div className="flex items-center gap-2 pt-1 text-sm">
                <span className="text-muted-foreground">Default (session) slice:</span>
                <select className="h-8 rounded-md border bg-background px-2 text-sm" value={defaultKey} onChange={(e) => setDefaultKey(e.target.value)}>
                  {slices.map((s) => (
                    <option key={refKeySnssai(s)} value={refKeySnssai(s)}>
                      SST{s.sst}
                      {s.sd ? `/${s.sd}` : ""}
                    </option>
                  ))}
                </select>
              </div>
            ) : null}
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <Field label="Default DNN">
              <Input className="font-mono" value={dnn} onChange={(e) => setDnn(e.target.value.trim())} />
            </Field>
            <Field label="UE-AMBR uplink">
              <Input value={ueAmbrUplink} onChange={(e) => setUeAmbrUplink(e.target.value)} />
            </Field>
            <Field label="UE-AMBR downlink">
              <Input value={ueAmbrDownlink} onChange={(e) => setUeAmbrDownlink(e.target.value)} />
            </Field>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Users className="size-4" /> Range
          </CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 gap-4 md:grid-cols-3">
          <Field label="Start SUPI" hint="imsi-<digits>; MSIN increments">
            <Input className="font-mono" value={imsiStart} onChange={(e) => setImsiStart(e.target.value.trim())} />
          </Field>
          <Field label="Count" hint="1..500">
            <Input type="number" value={count} onChange={(e) => setCount(Number(e.target.value))} />
          </Field>
          <div className="flex items-end">
            <span className="text-xs text-muted-foreground">
              {/^imsi-\d{6,20}$/.test(imsiStart) && count >= 1
                ? `${imsiStart} … imsi-${(BigInt(imsiStart.slice(5)) + BigInt(Math.max(0, count - 1))).toString().padStart(imsiStart.length - 5, "0")}`
                : "—"}
            </span>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Credentials</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <div className="flex flex-wrap gap-2">
            {(["derive", "fixed", "none"] as const).map((m) => (
              <button
                key={m}
                onClick={() => setAuthMode(m)}
                className={
                  "rounded-full border px-3 py-1 text-xs " +
                  (authMode === m ? "border-primary bg-primary/15" : "border-border text-muted-foreground hover:bg-muted")
                }
              >
                {m === "derive" ? "derive per-IMSI (SA-tester KDF)" : m === "fixed" ? "same K/OPc for all" : "no credentials"}
              </button>
            ))}
          </div>
          {authMode === "derive" ? (
            <Field label="KDF version" hint="K=sha256(imsi·MMT-K-·ver)[:16]; must match the tester">
              <Input className="w-24 font-mono" value={kdfVersion} onChange={(e) => setKdfVersion(e.target.value.trim())} />
            </Field>
          ) : authMode === "fixed" ? (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Field label="K" hint="32 hex">
                <Input className="font-mono" value={k} onChange={(e) => setK(e.target.value.trim())} />
              </Field>
              <Field label="OPc" hint="32 hex, optional">
                <Input className="font-mono" value={opc} onChange={(e) => setOpc(e.target.value.trim())} />
              </Field>
            </div>
          ) : null}
        </CardContent>
      </Card>

      <div className="flex items-center gap-3">
        <Button onClick={() => run.mutate()} disabled={run.isPending || !okToRun}>
          {run.isPending ? <Loader2 className="size-4 animate-spin" /> : <Users className="size-4" />}
          Provision {count} subscribers
        </Button>
        {run.isPending ? <span className="text-xs text-muted-foreground">writing to the UDR…</span> : null}
        {run.isError ? <span className="font-mono text-xs text-severity-critical">{(run.error as Error).message}</span> : null}
      </div>

      {run.data ? (
        <Card className="border-primary/40">
          <CardHeader>
            <CardTitle className="flex items-center gap-3 text-base">
              Result
              <Badge variant="cleared">{run.data.succeeded} ok</Badge>
              {run.data.failed ? <Badge variant="critical">{run.data.failed} failed</Badge> : null}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div className="max-h-72 space-y-1 overflow-y-auto font-mono text-xs">
              {run.data.results.map((r) => (
                <div key={r.supi} className="flex items-center gap-2">
                  {r.ok ? (
                    <CheckCircle2 className="size-3.5 text-severity-cleared" />
                  ) : (
                    <XCircle className="size-3.5 text-severity-critical" />
                  )}
                  <span>{r.supi}</span>
                  <span className="text-muted-foreground">{r.ok ? r.rf : r.error}</span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      ) : null}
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
