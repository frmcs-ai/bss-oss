"use client";

import * as React from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Cpu, Gauge, Layers, Rocket, ShieldCheck, Zap } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { StatusPill } from "@/components/common/status-pill";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { Scenario } from "@/lib/infra/scenarios";

interface ScenarioState {
  id: string;
  deployed: boolean;
  sync?: string;
  health?: string;
  members?: number;
  upfMode?: string;
}
interface InfraData {
  scenarios: Scenario[];
  state: ScenarioState[];
  canWrite: boolean;
  coreConfigured: boolean;
}

export default function Page() {
  const qc = useQueryClient();
  const { data, isLoading } = useQuery({
    queryKey: ["infra"],
    queryFn: async () => (await (await fetch("/api/infra")).json()) as InfraData,
    refetchInterval: 8000,
  });

  const deploy = useMutation({
    mutationFn: async (scenario: string) => {
      const res = await fetch("/api/infra", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ action: "deploy", scenario, reason: "portal infra page" }),
      });
      const body = await res.json();
      if (!res.ok) throw new Error(body.error ?? "deploy failed");
      return body as { ok: true; note?: string };
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["infra"] }),
  });

  const scenarios = data?.scenarios ?? [];
  const stateById = new Map((data?.state ?? []).map((s) => [s.id, s]));
  const monolithic = scenarios.filter((s) => s.core === "monolithic");
  const stateless = scenarios.filter((s) => s.core === "stateless");

  return (
    <div className="space-y-6">
      <PageHeader
        title="Infrastructure"
        subtitle="Deploy the 5G core bench combinations — data-plane (socket vs DPDK PMD) × resilience (monolithic vs stateless CNF). Backed by Argo CD + the core config API."
      />

      {deploy.data?.note ? (
        <div className="rounded-md border border-amber-500/40 bg-amber-500/10 px-4 py-2 text-sm text-amber-200">
          {deploy.data.note}
        </div>
      ) : null}
      {deploy.error ? (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-2 text-sm text-red-300">
          {(deploy.error as Error).message}
        </div>
      ) : null}

      <Section
        title="Monolithic core — data-plane axis"
        icon={<Zap className="size-4" />}
        hint="Single-VM core. Deploy flips infra_config.upf_mode on the running core (restart the UPF to apply). Provision the VM with deploy/aws/bootstrap.sh."
      >
        {isLoading
          ? <SkeletonRow n={2} />
          : monolithic.map((s) => (
              <ScenarioCard
                key={s.id}
                s={s}
                st={stateById.get(s.id)}
                canWrite={Boolean(data?.canWrite)}
                disabled={s.deployVia === "core-config" && !data?.coreConfigured}
                disabledReason="core not reachable (set CORE_CONFIG_URL)"
                busy={deploy.isPending && deploy.variables === s.id}
                onDeploy={() => deploy.mutate(s.id)}
              />
            ))}
      </Section>

      <Section
        title="Stateless CNF core — resilience axis"
        icon={<Layers className="size-4" />}
        hint="Kubernetes CNF core. Deploy triggers an Argo CD sync of the scenario's Application; scale + pod-kill live on the NF-Deployments page."
      >
        {isLoading
          ? <SkeletonRow n={2} />
          : stateless.map((s) => (
              <ScenarioCard
                key={s.id}
                s={s}
                st={stateById.get(s.id)}
                canWrite={Boolean(data?.canWrite)}
                busy={deploy.isPending && deploy.variables === s.id}
                onDeploy={() => deploy.mutate(s.id)}
              />
            ))}
      </Section>
    </div>
  );
}

function Section({
  title,
  icon,
  hint,
  children,
}: {
  title: string;
  icon: React.ReactNode;
  hint: string;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-3">
      <div className="flex items-center gap-2">
        {icon}
        <h2 className="text-sm font-semibold">{title}</h2>
      </div>
      <p className="text-xs text-muted-foreground">{hint}</p>
      <div className="grid gap-4 md:grid-cols-2">{children}</div>
    </section>
  );
}

function ScenarioCard({
  s,
  st,
  canWrite,
  busy,
  disabled,
  disabledReason,
  onDeploy,
}: {
  s: Scenario;
  st?: ScenarioState;
  canWrite: boolean;
  busy: boolean;
  disabled?: boolean;
  disabledReason?: string;
  onDeploy: () => void;
}) {
  const deployed = st?.deployed;
  return (
    <Card>
      <CardHeader className="flex flex-row items-start justify-between gap-2 space-y-0">
        <div>
          <CardTitle className="text-base">{s.title}</CardTitle>
          <div className="mt-1 flex flex-wrap gap-1">
            <code className="rounded bg-muted px-1.5 py-0.5 text-xs">{s.id}</code>
            <Badge variant={s.dataPlane === "pmd" ? "default" : "secondary"}>
              {s.dataPlane === "pmd" ? "DPDK PMD" : "socket/TUN"}
            </Badge>
            {s.enaExpress ? <Badge variant="outline">ENA Express</Badge> : null}
          </div>
        </div>
        <StatusPill
          status={deployed ? "deployed" : st?.sync ?? st?.upfMode ?? "idle"}
          tone={deployed ? "ok" : st?.health === "Degraded" ? "crit" : "muted"}
        />
      </CardHeader>
      <CardContent className="space-y-3">
        <dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-xs">
          <Row icon={<Cpu className="size-3" />} k="Instance" v={s.instance} />
          <Row icon={<Layers className="size-3" />} k="Topology" v={s.topology} />
          <Row icon={<Gauge className="size-3" />} k="Replicas" v={s.replicas} />
          <Row icon={<ShieldCheck className="size-3" />} k="Failover" v={s.failover} />
        </dl>
        <p className="text-xs text-muted-foreground">{s.proves}</p>
        <div className="flex items-center justify-between">
          <span className="text-xs text-muted-foreground">{s.costHint}</span>
          <Button
            size="sm"
            disabled={!canWrite || busy || disabled}
            onClick={onDeploy}
            title={disabled ? disabledReason : canWrite ? "" : "requires admin / noc.engineer"}
          >
            <Rocket className="mr-1 size-3" />
            {busy ? "Deploying…" : s.deployVia === "core-config" ? "Set mode" : "Deploy / Sync"}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

function Row({ icon, k, v }: { icon: React.ReactNode; k: string; v: string }) {
  return (
    <>
      <dt className="flex items-center gap-1 text-muted-foreground">
        {icon}
        {k}
      </dt>
      <dd className="text-right font-medium">{v}</dd>
    </>
  );
}

function SkeletonRow({ n }: { n: number }) {
  return (
    <>
      {Array.from({ length: n }).map((_, i) => (
        <Skeleton key={i} className="h-48 w-full" />
      ))}
    </>
  );
}
