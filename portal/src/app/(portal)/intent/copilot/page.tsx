"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, Loader2, Sparkles, Wand2 } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import type { Expectation } from "@/lib/intent/client";

interface Proposal {
  intentName: string;
  expectations: Expectation[];
  rationale: string;
  grounded: boolean;
  provider: string;
  warnings: string[];
}

const EXAMPLES = [
  "Guarantee under 20 ms end-to-end latency and 99.99% availability for the mission-critical FRMCS slice",
  "Keep registration success above 99.9% and cap registered UEs at 1000 on slice SST 1",
  "Ensure at least 500 Mbps downlink throughput on the FRMCS slice",
];

export default function Page() {
  const qc = useQueryClient();
  const [goal, setGoal] = useState("");
  const [proposal, setProposal] = useState<Proposal | null>(null);
  const [applied, setApplied] = useState<{ id: string } | null>(null);

  const propose = useMutation({
    mutationFn: async () => {
      const res = await fetch("/api/intent/copilot", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ goal }),
      });
      const body = (await res.json()) as { proposal?: Proposal; error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body.proposal!;
    },
    onSuccess: (p) => {
      setProposal(p);
      setApplied(null);
    },
  });

  const apply = useMutation({
    mutationFn: async () => {
      if (!proposal) throw new Error("nothing to apply");
      const res = await fetch("/api/intent", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          name: proposal.intentName,
          intentExpectation: proposal.expectations,
        }),
      });
      const body = (await res.json()) as { intent?: { id: string }; error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      return body.intent!;
    },
    onSuccess: (i) => {
      setApplied({ id: i.id });
      qc.invalidateQueries({ queryKey: ["intents"] });
    },
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Intent Copilot"
        subtitle="State a goal in plain language — the copilot proposes a grounded TS 28.312 intent. You review, then apply."
      />

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <Wand2 className="size-4" /> Operator goal
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <textarea
            className="min-h-[90px] w-full rounded-md border bg-background p-3 text-sm"
            placeholder="e.g. Guarantee under 20 ms latency and 99.99% availability for the FRMCS mission-critical slice"
            value={goal}
            onChange={(e) => setGoal(e.target.value)}
          />
          <div className="flex flex-wrap gap-2">
            {EXAMPLES.map((ex) => (
              <button
                key={ex}
                onClick={() => setGoal(ex)}
                className="rounded-full border px-3 py-1 text-xs text-muted-foreground hover:bg-muted"
              >
                {ex.length > 48 ? ex.slice(0, 45) + "…" : ex}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-3">
            <Button onClick={() => propose.mutate()} disabled={propose.isPending || goal.trim().length < 3}>
              {propose.isPending ? <Loader2 className="size-4 animate-spin" /> : <Sparkles className="size-4" />}
              Propose intent
            </Button>
            {propose.isError ? (
              <span className="font-mono text-xs text-severity-critical">
                {(propose.error as Error).message}
              </span>
            ) : null}
          </div>
        </CardContent>
      </Card>

      {proposal ? (
        <Card className="border-primary/40">
          <CardHeader>
            <CardTitle className="flex flex-wrap items-center justify-between gap-2">
              <span>Proposed intent — review before applying</span>
              <span className="flex items-center gap-2">
                <Badge variant={proposal.grounded ? "info" : "warning"}>
                  {proposal.grounded ? "LLM-proposed" : "rule-based"}
                </Badge>
                <span className="font-mono text-[11px] text-muted-foreground">{proposal.provider}</span>
              </span>
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div>
              <div className="text-xs text-muted-foreground">Intent name</div>
              <div className="font-medium">{proposal.intentName}</div>
              <p className="mt-1 text-sm text-muted-foreground">{proposal.rationale}</p>
            </div>

            {proposal.warnings.length ? (
              <div className="space-y-1 rounded-md border border-severity-warning/40 bg-severity-warning/10 p-2">
                {proposal.warnings.map((w, i) => (
                  <div key={i} className="flex items-center gap-2 text-xs">
                    <AlertTriangle className="size-3.5 text-severity-warning" /> {w}
                  </div>
                ))}
              </div>
            ) : null}

            <div className="space-y-2">
              <div className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                Expectations (TS 28.312 networkKpi)
              </div>
              {proposal.expectations.length === 0 ? (
                <p className="text-sm text-muted-foreground">
                  No expectations derived — refine the goal or edit manually.
                </p>
              ) : (
                proposal.expectations.map((e) => (
                  <div key={e.id} className="rounded-md border p-3 text-sm">
                    <div className="flex items-center justify-between">
                      <span className="font-mono text-xs">{e.id}</span>
                      <Badge variant="outline">{e.kpi}</Badge>
                    </div>
                    <div className="mt-2 grid grid-cols-2 gap-x-4 gap-y-1 text-xs md:grid-cols-4">
                      <Field label="Scope">
                        SST {e.scope?.sst}
                        {e.scope?.sd ? ` / SD ${e.scope.sd}` : ""}
                        {e.scope?.dnn ? ` / ${e.scope.dnn}` : ""}
                      </Field>
                      <Field label="Target">
                        {e.target?.operator === "lte" ? "≤" : "≥"} {e.target?.value} {e.target?.unit}
                      </Field>
                      <Field label="KPI">{e.kpi}</Field>
                    </div>
                    <div className="mt-2">
                      <div className="text-[10px] uppercase tracking-wide text-muted-foreground">
                        PromQL (evaluation)
                      </div>
                      <code className="block overflow-x-auto rounded bg-muted/50 p-1.5 font-mono text-[11px]">
                        {e.promql}
                      </code>
                    </div>
                  </div>
                ))
              )}
            </div>

            <div className="flex items-center gap-3 border-t pt-3">
              <Button
                onClick={() => apply.mutate()}
                disabled={apply.isPending || proposal.expectations.length === 0 || !!applied}
              >
                {apply.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
                Apply intent
              </Button>
              <span className="text-xs text-muted-foreground">
                Applying posts to intent-oss (TMF921/TS 28.312) — nothing was changed until you click.
              </span>
            </div>

            {apply.isError ? (
              <div className="flex items-center gap-2 rounded-md border border-severity-critical/40 bg-severity-critical/10 p-2 text-sm">
                <span className="font-mono text-xs text-severity-critical">
                  {(apply.error as Error).message}
                </span>
              </div>
            ) : null}
            {applied ? (
              <div className="flex items-center gap-2 rounded-md border border-severity-cleared/40 bg-severity-cleared/10 p-2 text-sm">
                <CheckCircle2 className="size-4 text-severity-cleared" />
                <span>
                  Applied as <span className="font-mono">{applied.id}</span> —{" "}
                  <Link href="/intent" className="underline">
                    view intents
                  </Link>
                  . The assurance loop now evaluates it.
                </span>
              </div>
            ) : null}
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <div className="text-[10px] uppercase tracking-wide text-muted-foreground">{label}</div>
      <div className="font-mono">{children}</div>
    </div>
  );
}
