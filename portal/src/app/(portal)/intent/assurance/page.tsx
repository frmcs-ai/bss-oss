"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Activity, AlertTriangle, ArrowRight, Loader2, ShieldCheck, Wrench } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import type { Expectation, Intent } from "@/lib/intent/client";

interface IntentsResp {
  live: boolean;
  intents: Intent[];
}

interface RemediationAction {
  className: string;
  id: string;
  attribute: string;
  currentHint: string;
  proposed: unknown;
  specRef: string;
  rationale: string;
}
interface Proposal {
  summary: string;
  actions: RemediationAction[];
  grounded: boolean;
  provider: string;
  warnings: string[];
}

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["intents"],
    queryFn: async () => (await (await fetch("/api/intent")).json()) as IntentsResp,
  });
  const [selId, setSelId] = useState<string | null>(null);
  const intents = data?.intents ?? [];
  const selected = intents.find((i) => i.id === selId) ?? intents[0];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Assurance"
        subtitle="Intent health + the L3 remediation advisor — when an SLA breaches, propose a grounded corrective reconfiguration (propose-then-apply)."
      />
      {data && !data.live ? (
        <div className="rounded-md border border-severity-major/40 bg-severity-major/10 p-3 text-sm">
          intent-oss unreachable — showing demo intents.
        </div>
      ) : null}
      <div className="grid gap-4 lg:grid-cols-[320px_1fr]">
        <Card>
          <CardHeader>
            <CardTitle className="text-sm">Intents</CardTitle>
          </CardHeader>
          <CardContent className="space-y-1">
            {isLoading ? (
              <Skeleton className="h-40" />
            ) : intents.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                No intents.{" "}
                <Link href="/intent/copilot" className="underline">
                  Create one with the copilot
                </Link>
                .
              </p>
            ) : (
              intents.map((it) => (
                <button
                  key={it.id}
                  onClick={() => setSelId(it.id)}
                  className={
                    "w-full rounded-md border px-3 py-2 text-start text-sm transition-colors " +
                    ((selected?.id ?? null) === it.id
                      ? "border-primary bg-primary/10"
                      : "border-border hover:bg-muted")
                  }
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate">{it.name ?? it.id}</span>
                    <StateBadge state={it.state} />
                  </div>
                  <div className="font-mono text-[11px] text-muted-foreground">{it.id}</div>
                </button>
              ))
            )}
          </CardContent>
        </Card>

        {selected ? <IntentPanel intent={selected} /> : <div />}
      </div>
    </div>
  );
}

function IntentPanel({ intent }: { intent: Intent }) {
  // Observed samples: pre-seed a plausible breach so the advisor is
  // demonstrable without a live metrics pipeline (what-if). The operator
  // edits these; in production they come from the assessment loop.
  const [observed, setObserved] = useState<Record<string, string>>(() => {
    const o: Record<string, string> = {};
    for (const e of intent.intentExpectation) o[e.id] = breachValue(e);
    return o;
  });
  const [proposal, setProposal] = useState<Proposal | null>(null);

  const propose = useMutation({
    mutationFn: async () => {
      const obs: Record<string, number> = {};
      for (const [k, v] of Object.entries(observed)) if (v !== "") obs[k] = Number(v);
      const res = await fetch("/api/intent/remediation", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ intentId: intent.id, observed: obs }),
      });
      const body = (await res.json()) as { proposal?: Proposal; error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body.proposal!;
    },
    onSuccess: (p) => setProposal(p),
  });

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Activity className="size-4" /> {intent.name ?? intent.id}
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <p className="text-xs text-muted-foreground">
            Observed KPI samples (from the assessment loop; edit for a what-if). A sample outside
            its target is a breach the advisor will remediate.
          </p>
          {intent.intentExpectation.map((e) => (
            <div key={e.id} className="flex flex-wrap items-center gap-3 rounded-md border p-2 text-sm">
              <Badge variant="outline">{e.kpi}</Badge>
              <span className="text-xs text-muted-foreground">
                target {e.target?.operator === "lte" ? "≤" : "≥"} {e.target?.value} {e.target?.unit}
                {" · SST "}
                {e.scope?.sst}
                {e.scope?.sd ? `/SD ${e.scope.sd}` : ""}
              </span>
              <label className="ml-auto flex items-center gap-2 text-xs">
                observed
                <Input
                  className="h-8 w-24"
                  value={observed[e.id] ?? ""}
                  onChange={(ev) => setObserved((o) => ({ ...o, [e.id]: ev.target.value }))}
                />
                {e.target?.unit}
              </label>
              {isBreach(e, observed[e.id]) ? (
                <Badge variant="critical">breach</Badge>
              ) : (
                <Badge variant="cleared">ok</Badge>
              )}
            </div>
          ))}
          <Button onClick={() => propose.mutate()} disabled={propose.isPending}>
            {propose.isPending ? <Loader2 className="size-4 animate-spin" /> : <Wrench className="size-4" />}
            Propose remediation
          </Button>
          {propose.isError ? (
            <span className="ml-3 font-mono text-xs text-severity-critical">
              {(propose.error as Error).message}
            </span>
          ) : null}
        </CardContent>
      </Card>

      {proposal ? (
        <Card className="border-primary/40">
          <CardHeader>
            <CardTitle className="flex flex-wrap items-center justify-between gap-2 text-base">
              <span className="flex items-center gap-2">
                {proposal.actions.length ? (
                  <Wrench className="size-4" />
                ) : (
                  <ShieldCheck className="size-4 text-severity-cleared" />
                )}
                Remediation proposal
              </span>
              <span className="flex items-center gap-2">
                <Badge variant={proposal.grounded ? "info" : "warning"}>
                  {proposal.grounded ? "LLM-proposed" : "playbook"}
                </Badge>
                {proposal.provider ? (
                  <span className="font-mono text-[11px] text-muted-foreground">{proposal.provider}</span>
                ) : null}
              </span>
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-3">
            <p className="text-sm">{proposal.summary}</p>
            {proposal.warnings.map((w, i) => (
              <div key={i} className="flex items-center gap-2 text-xs text-severity-warning">
                <AlertTriangle className="size-3.5" /> {w}
              </div>
            ))}
            {proposal.actions.map((a, i) => (
              <div key={i} className="rounded-md border p-3 text-sm">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-xs">
                    {a.className} / {a.id}
                  </span>
                  <span className="font-mono text-[10px] text-muted-foreground">{a.specRef}</span>
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-2 font-mono text-xs">
                  <span className="text-muted-foreground">{a.attribute}</span>
                  <span className="text-muted-foreground">{a.currentHint}</span>
                  <ArrowRight className="size-3.5" />
                  <Badge variant="cleared">{JSON.stringify(a.proposed)}</Badge>
                </div>
                <p className="mt-2 text-xs text-muted-foreground">{a.rationale}</p>
                <div className="mt-2">
                  <Link href={`/config/${a.className}`}>
                    <Button variant="outline" size="sm">
                      Apply in Config editor <ArrowRight className="size-3.5" />
                    </Button>
                  </Link>
                </div>
              </div>
            ))}
            {proposal.actions.length === 0 ? null : (
              <p className="text-[11px] text-muted-foreground">
                Applying opens the TS 28.541 MOI in the Config editor with full context — no blind
                write. Config changes flow through the Provisioning MnS (TS 28.532), audited on the
                TMF688 spine.
              </p>
            )}
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

function StateBadge({ state }: { state: string }) {
  const tone =
    state === "fulfilled" ? "cleared" : state === "degraded" ? "warning" : state === "failed" ? "critical" : "info";
  return <Badge variant={tone as never}>{state}</Badge>;
}

/** Seed a value that breaches the target, to demo the advisor. */
function breachValue(e: Expectation): string {
  if (!e.target) return "";
  return String(e.target.operator === "lte" ? e.target.value * 1.5 : e.target.value * 0.9);
}

function isBreach(e: Expectation, raw?: string): boolean {
  if (!e.target || raw === undefined || raw === "") return false;
  const v = Number(raw);
  return e.target.operator === "lte" ? v > e.target.value : v < e.target.value;
}
