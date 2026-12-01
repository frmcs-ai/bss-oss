"use client";

import * as React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Boxes,
  CheckCircle2,
  FileKey2,
  GitPullRequestArrow,
  RadioTower,
  ShieldCheck,
} from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type {
  CreatePlanInput,
  DeploymentExecution,
  DeploymentPlan,
  ExecutionAction,
  ReleaseManifest,
  SoftwareInventoryItem,
} from "@/lib/swlcm/client";

type ReleasesResponse = { releases: ReleaseManifest[]; canWrite: boolean; error?: string };
type PlansResponse = { plans: DeploymentPlan[]; canWrite: boolean; error?: string };
type ExecutionsResponse = { executions: DeploymentExecution[]; canWrite: boolean; error?: string };
type ExecutorsResponse = { executors: string[]; error?: string };
type InventoryResponse = { items: SoftwareInventoryItem[]; error?: string };

async function getJSON<T>(url: string): Promise<T> {
  return (await (await fetch(url, { cache: "no-store" })).json()) as T;
}

export default function SoftwareReleasesPage() {
  const releases = useQuery({
    queryKey: ["software.releases"],
    queryFn: () => getJSON<ReleasesResponse>("/api/software/releases"),
    refetchInterval: 30_000,
  });
  const plans = useQuery({
    queryKey: ["software.plans"],
    queryFn: () => getJSON<PlansResponse>("/api/software/plans"),
    refetchInterval: 10_000,
  });
  const executions = useQuery({
    queryKey: ["software.executions"],
    queryFn: () => getJSON<ExecutionsResponse>("/api/software/executions"),
    refetchInterval: 5_000,
  });
  const executors = useQuery({
    queryKey: ["software.executors"],
    queryFn: () => getJSON<ExecutorsResponse>("/api/software/executors"),
    refetchInterval: 30_000,
  });
  const inventory = useQuery({
    queryKey: ["software.inventory"],
    queryFn: () => getJSON<InventoryResponse>("/api/software/inventory"),
    refetchInterval: 10_000,
  });
  const releaseRows = releases.data?.releases ?? [];
  const planRows = plans.data?.plans ?? [];
  const executionRows = executions.data?.executions ?? [];
  const inventoryRows = inventory.data?.items ?? [];
  const active = executionRows.filter(
    (item) => !["COMPLETED", "ROLLED_BACK", "FAILED", "ABORTED"].includes(item.state),
  ).length;
  return (
    <div className="space-y-6">
      <PageHeader
        title="Software & Releases"
        subtitle="Immutable release sets, explicit rollout plans, approval, domain execution, health evidence and rollback."
      />
      <section className="grid gap-4 md:grid-cols-5">
        <Tile
          icon={<FileKey2 className="size-4" />}
          label="Signed releases"
          value={releaseRows.length}
        />
        <Tile
          icon={<RadioTower className="size-4" />}
          label="Managed targets"
          value={inventoryRows.length}
        />
        <Tile
          icon={<GitPullRequestArrow className="size-4" />}
          label="Deployment plans"
          value={planRows.length}
        />
        <Tile icon={<RadioTower className="size-4" />} label="Active executions" value={active} />
        <Tile
          icon={<Boxes className="size-4" />}
          label="Domain executors"
          value={executors.data?.executors.length ?? 0}
        />
      </section>
      {[
        releases.data?.error,
        plans.data?.error,
        executions.data?.error,
        executors.data?.error,
        inventory.data?.error,
      ]
        .filter(Boolean)
        .map((message) => (
          <ErrorBanner key={message} message="Release service unavailable" hint={message!} />
        ))}
      <Card>
        <CardContent className="flex flex-wrap items-center gap-3 p-4 text-sm">
          <ShieldCheck className="size-5 text-emerald-500" />
          <strong>Enforced boundary</strong>
          <span className="text-muted-foreground">
            BSS/OSS selects an immutable release and policy. SMO/GitOps owns execution. Packages
            never overwrite CU/DU local configuration.
          </span>
        </CardContent>
      </Card>
      <Tabs defaultValue="inventory">
        <TabsList>
          <TabsTrigger value="inventory">Inventory</TabsTrigger>
          <TabsTrigger value="releases">Releases</TabsTrigger>
          <TabsTrigger value="plans">Plans</TabsTrigger>
          <TabsTrigger value="executions">Executions</TabsTrigger>
        </TabsList>
        <TabsContent value="inventory" className="mt-4">
          <InventoryTable rows={inventoryRows} loading={inventory.isLoading} />
        </TabsContent>
        <TabsContent value="releases" className="mt-4">
          <ReleaseTable
            rows={releaseRows}
            loading={releases.isLoading}
            canWrite={releases.data?.canWrite ?? false}
          />
        </TabsContent>
        <TabsContent value="plans" className="mt-4">
          <PlanTable
            rows={planRows}
            releases={releaseRows}
            executors={executors.data?.executors ?? []}
            loading={plans.isLoading}
            canWrite={plans.data?.canWrite ?? false}
          />
        </TabsContent>
        <TabsContent value="executions" className="mt-4">
          <ExecutionTable
            rows={executionRows}
            loading={executions.isLoading}
            canWrite={executions.data?.canWrite ?? false}
          />
        </TabsContent>
      </Tabs>
    </div>
  );
}

function InventoryTable({ rows, loading }: { rows: SoftwareInventoryItem[]; loading: boolean }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Estate software inventory</CardTitle>
        <p className="text-sm text-muted-foreground">
          Desired and observed immutable releases reported by each authoritative domain executor.
        </p>
      </CardHeader>
      <CardContent className="p-0">
        {loading ? (
          <Skeleton className="m-4 h-48" />
        ) : rows.length === 0 ? (
          <div className="p-4">
            <EmptyState
              title="No inventory reported"
              hint="Check SMO/GitOps executor connectivity and registration."
            />
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Target</TableHead>
                <TableHead>Desired release</TableHead>
                <TableHead>Observed release</TableHead>
                <TableHead>Components</TableHead>
                <TableHead>Health</TableHead>
                <TableHead>Observed</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((item) => (
                <TableRow key={`${item.kind}-${item.domainId}-${item.id}`}>
                  <TableCell>
                    <div className="font-medium">
                      {item.domainId}/{item.id}
                    </div>
                    <div className="text-xs text-muted-foreground">{item.kind}</div>
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {item.desiredManifestId || "not assigned"}
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {item.observedManifestId || "not reported"}
                    {item.drift ? (
                      <Badge className="ml-2" variant="destructive">
                        drift
                      </Badge>
                    ) : null}
                  </TableCell>
                  <TableCell>
                    {item.components.map((component) => (
                      <Badge className="mr-1" variant="outline" key={component.role}>
                        {component.role} {component.version}
                      </Badge>
                    ))}
                  </TableCell>
                  <TableCell>
                    <StatusPill
                      status={item.health}
                      tone={
                        item.health === "HEALTHY"
                          ? "ok"
                          : item.health === "DEGRADED"
                            ? "crit"
                            : "muted"
                      }
                    />
                  </TableCell>
                  <TableCell className="text-xs">
                    <Timestamp value={item.lastObservedAt} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}

function Tile({ icon, label, value }: { icon: React.ReactNode; label: string; value: number }) {
  return (
    <Card>
      <CardContent className="flex items-center gap-3 p-4">
        <span className="text-primary">{icon}</span>
        <div>
          <div className="text-2xl font-semibold tabular-nums">{value}</div>
          <div className="text-xs text-muted-foreground">{label}</div>
        </div>
      </CardContent>
    </Card>
  );
}

function ReleaseTable({
  rows,
  loading,
  canWrite,
}: {
  rows: ReleaseManifest[];
  loading: boolean;
  canWrite: boolean;
}) {
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between">
        <div>
          <CardTitle>Approved release catalog</CardTitle>
          <p className="mt-1 text-sm text-muted-foreground">
            Every artifact is digest-pinned with signature, SBOM, provenance, schema and local-spec
            evidence.
          </p>
        </div>
        {canWrite ? <RegisterRelease /> : null}
      </CardHeader>
      <CardContent className="p-0">
        {loading ? (
          <Skeleton className="m-4 h-48" />
        ) : rows.length === 0 ? (
          <div className="p-4">
            <EmptyState
              title="No releases registered"
              hint="Register a complete signed release manifest before creating a plan."
            />
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Release</TableHead>
                <TableHead>Product / version</TableHead>
                <TableHead>Artifacts</TableHead>
                <TableHead>Specification evidence</TableHead>
                <TableHead>Registered</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((release) => (
                <TableRow key={release.id}>
                  <TableCell className="font-mono text-xs">{release.id}</TableCell>
                  <TableCell>
                    <div>{release.product}</div>
                    <div className="font-mono text-xs text-muted-foreground">{release.version}</div>
                  </TableCell>
                  <TableCell>
                    {release.artifacts.map((artifact) => (
                      <Badge variant="outline" className="mr-1" key={artifact.name}>
                        {artifact.role}
                      </Badge>
                    ))}
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {release.specs.length} pinned document(s)
                  </TableCell>
                  <TableCell className="text-xs">
                    <Timestamp value={release.createdAt} />
                    <div className="text-muted-foreground">{release.createdBy}</div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}

function RegisterRelease() {
  const query = useQueryClient();
  const [open, setOpen] = React.useState(false);
  const [body, setBody] = React.useState("");
  const [error, setError] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  async function submit() {
    setBusy(true);
    setError("");
    try {
      const parsed = JSON.parse(body) as ReleaseManifest;
      const response = await fetch("/api/software/releases", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(parsed),
      });
      const result = (await response.json()) as { error?: string };
      if (!response.ok) throw new Error(result.error ?? `HTTP ${response.status}`);
      await query.invalidateQueries({ queryKey: ["software.releases"] });
      setOpen(false);
      setBody("");
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button>Register release</Button>
      </DialogTrigger>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>Register immutable release</DialogTitle>
          <DialogDescription>
            Paste the signed <code>mmt.release-manifest/v1</code> JSON produced by the release
            pipeline. Mutable tags and missing evidence are rejected.
          </DialogDescription>
        </DialogHeader>
        <textarea
          className="min-h-80 w-full rounded-md border bg-background p-3 font-mono text-xs"
          value={body}
          onChange={(event) => setBody(event.target.value)}
          spellCheck={false}
          placeholder="Signed release manifest JSON"
        />
        {error ? <p className="text-sm text-severity-critical">{error}</p> : null}
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">Cancel</Button>
          </DialogClose>
          <Button onClick={submit} disabled={busy || !body.trim()}>
            Validate and register
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function PlanTable({
  rows,
  releases,
  executors,
  loading,
  canWrite,
}: {
  rows: DeploymentPlan[];
  releases: ReleaseManifest[];
  executors: string[];
  loading: boolean;
  canWrite: boolean;
}) {
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between">
        <div>
          <CardTitle>Deployment plans</CardTitle>
          <p className="mt-1 text-sm text-muted-foreground">
            Immutable target set, maintenance window, wave policy, gates and rollback policy.
          </p>
        </div>
        {canWrite ? <CreatePlan releases={releases} executors={executors} /> : null}
      </CardHeader>
      <CardContent className="p-0">
        {loading ? (
          <Skeleton className="m-4 h-48" />
        ) : rows.length === 0 ? (
          <div className="p-4">
            <EmptyState
              title="No deployment plans"
              hint="Create a plan from a registered release."
            />
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Plan</TableHead>
                <TableHead>Release</TableHead>
                <TableHead>Targets</TableHead>
                <TableHead>Window</TableHead>
                <TableHead>Approval</TableHead>
                <TableHead className="text-end">Action</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((plan) => (
                <TableRow key={plan.id}>
                  <TableCell>
                    <div className="font-mono text-xs">{plan.id}</div>
                    <div className="text-xs text-muted-foreground">{plan.changeRef}</div>
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {plan.manifestId}
                    <div className="text-muted-foreground">{plan.executorId}</div>
                  </TableCell>
                  <TableCell>
                    {plan.targets.flatMap((target) =>
                      target.ids.map((id) => (
                        <Badge className="mr-1" variant="outline" key={`${target.domainId}-${id}`}>
                          {target.domainId}/{id}
                        </Badge>
                      )),
                    )}
                  </TableCell>
                  <TableCell className="text-xs">
                    <Timestamp value={plan.window.notBefore} /> →{" "}
                    <Timestamp value={plan.window.notAfter} />
                  </TableCell>
                  <TableCell>
                    {plan.approval ? (
                      <StatusPill status="APPROVED" tone="ok" />
                    ) : (
                      <StatusPill status="AWAITING" tone="warn" />
                    )}
                  </TableCell>
                  <TableCell className="text-end">
                    {canWrite ? <PlanActions plan={plan} /> : null}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}

function PlanActions({ plan }: { plan: DeploymentPlan }) {
  const query = useQueryClient();
  const [reason, setReason] = React.useState("");
  const [open, setOpen] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");
  async function action(name: "approve" | "execute") {
    setBusy(true);
    setError("");
    try {
      const response = await fetch(`/api/software/plans/${encodeURIComponent(plan.id)}/${name}`, {
        method: "POST",
        headers: name === "approve" ? { "content-type": "application/json" } : undefined,
        body: name === "approve" ? JSON.stringify({ reason }) : undefined,
      });
      const result = (await response.json()) as { error?: string };
      if (!response.ok) throw new Error(result.error ?? `HTTP ${response.status}`);
      await Promise.all([
        query.invalidateQueries({ queryKey: ["software.plans"] }),
        query.invalidateQueries({ queryKey: ["software.executions"] }),
      ]);
      setOpen(false);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }
  if (plan.approval)
    return (
      <Button size="sm" onClick={() => action("execute")} disabled={busy}>
        Execute
      </Button>
    );
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          Review & approve
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Approve {plan.id}</DialogTitle>
          <DialogDescription>
            Approval freezes this plan. Execution is a separate, auditable action.
          </DialogDescription>
        </DialogHeader>
        <Label htmlFor="approval-reason">Approval reason</Label>
        <Input
          id="approval-reason"
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        />
        {error ? <p className="text-sm text-severity-critical">{error}</p> : null}
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">Cancel</Button>
          </DialogClose>
          <Button disabled={busy || !reason.trim()} onClick={() => action("approve")}>
            Approve plan
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function CreatePlan({ releases, executors }: { releases: ReleaseManifest[]; executors: string[] }) {
  const query = useQueryClient();
  const [open, setOpen] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");
  const [form, setForm] = React.useState({
    release: "",
    executor: "",
    kind: "gnb" as "gnb" | "application",
    domain: "",
    ids: "",
    from: "",
    to: "",
    canary: "",
    wave: "",
    parallel: "",
    auto: false,
    interfaces: "",
    oneUE: false,
    soak: "",
    errorRate: "",
    faults: "",
    rollback: "",
    change: "",
  });
  const set = (key: keyof typeof form, value: string | boolean) =>
    setForm((current) => ({ ...current, [key]: value }));
  async function submit() {
    setBusy(true);
    setError("");
    try {
      const payload: CreatePlanInput = {
        schemaVersion: "mmt.deployment-plan/v1",
        manifestId: form.release,
        executorId: form.executor,
        targets: [
          {
            kind: form.kind,
            domainId: form.domain,
            ids: form.ids
              .split(",")
              .map((v) => v.trim())
              .filter(Boolean),
          },
        ],
        window: {
          notBefore: new Date(form.from).toISOString(),
          notAfter: new Date(form.to).toISOString(),
        },
        rollout: {
          canaryCount: Number(form.canary),
          waveSize: Number(form.wave),
          maxParallel: Number(form.parallel),
          autoPromote: form.auto,
        },
        gates: {
          requirePreflight: true,
          requireSnapshot: true,
          interfaces: form.interfaces
            .split(",")
            .map((v) => v.trim())
            .filter(Boolean),
          requireOneUE: form.oneUE,
          soakSeconds: Number(form.soak),
          maxErrorRate: Number(form.errorRate),
          maxActiveFaults: Number(form.faults),
        },
        rollback: {
          onGateFailure: true,
          restoreSnapshot: true,
          deadlineSeconds: Number(form.rollback),
        },
        changeRef: form.change,
      };
      const response = await fetch("/api/software/plans", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(payload),
      });
      const result = (await response.json()) as { error?: string };
      if (!response.ok) throw new Error(result.error ?? `HTTP ${response.status}`);
      await query.invalidateQueries({ queryKey: ["software.plans"] });
      setOpen(false);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button disabled={!releases.length || !executors.length}>Create plan</Button>
      </DialogTrigger>
      <DialogContent className="max-h-[90vh] max-w-3xl overflow-y-auto">
        <DialogHeader>
          <DialogTitle>Create deployment plan</DialogTitle>
          <DialogDescription>
            All operational values are explicit. Preflight, snapshot and rollback-on-failure are
            mandatory safety invariants.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 md:grid-cols-2">
          <Field label="Release">
            <select
              className="h-9 w-full rounded-md border bg-background px-3 text-sm"
              value={form.release}
              onChange={(e) => set("release", e.target.value)}
            >
              <option value="">Select</option>
              {releases.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.id}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Executor">
            <select
              className="h-9 w-full rounded-md border bg-background px-3 text-sm"
              value={form.executor}
              onChange={(e) => set("executor", e.target.value)}
            >
              <option value="">Select</option>
              {executors.map((v) => (
                <option key={v} value={v}>
                  {v}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Target kind">
            <select
              className="h-9 w-full rounded-md border bg-background px-3 text-sm"
              value={form.kind}
              onChange={(e) => set("kind", e.target.value)}
            >
              <option value="gnb">gNB</option>
              <option value="application">Application</option>
            </select>
          </Field>
          <Field label="Domain ID">
            <Input value={form.domain} onChange={(e) => set("domain", e.target.value)} />
          </Field>
          <Field label="Target IDs (comma-separated)">
            <Input value={form.ids} onChange={(e) => set("ids", e.target.value)} />
          </Field>
          <Field label="Change reference">
            <Input value={form.change} onChange={(e) => set("change", e.target.value)} />
          </Field>
          <Field label="Not before">
            <Input
              type="datetime-local"
              value={form.from}
              onChange={(e) => set("from", e.target.value)}
            />
          </Field>
          <Field label="Not after">
            <Input
              type="datetime-local"
              value={form.to}
              onChange={(e) => set("to", e.target.value)}
            />
          </Field>
          <Field label="Canary count">
            <Input
              type="number"
              min="1"
              value={form.canary}
              onChange={(e) => set("canary", e.target.value)}
            />
          </Field>
          <Field label="Wave size">
            <Input
              type="number"
              min="1"
              value={form.wave}
              onChange={(e) => set("wave", e.target.value)}
            />
          </Field>
          <Field label="Maximum parallel">
            <Input
              type="number"
              min="1"
              value={form.parallel}
              onChange={(e) => set("parallel", e.target.value)}
            />
          </Field>
          <Field label="Soak seconds">
            <Input
              type="number"
              min="1"
              value={form.soak}
              onChange={(e) => set("soak", e.target.value)}
            />
          </Field>
          <Field label="Interface gates">
            <Input value={form.interfaces} onChange={(e) => set("interfaces", e.target.value)} />
          </Field>
          <Field label="Maximum error rate (0–1)">
            <Input
              type="number"
              min="0"
              max="1"
              step="0.001"
              value={form.errorRate}
              onChange={(e) => set("errorRate", e.target.value)}
            />
          </Field>
          <Field label="Maximum active faults">
            <Input
              type="number"
              min="0"
              value={form.faults}
              onChange={(e) => set("faults", e.target.value)}
            />
          </Field>
          <Field label="Rollback deadline seconds">
            <Input
              type="number"
              min="1"
              value={form.rollback}
              onChange={(e) => set("rollback", e.target.value)}
            />
          </Field>
        </div>
        <div className="flex flex-wrap gap-4 text-sm">
          <label>
            <input
              type="checkbox"
              className="mr-2"
              checked={form.auto}
              onChange={(e) => set("auto", e.target.checked)}
            />
            Auto-promote
          </label>
          <label>
            <input
              type="checkbox"
              className="mr-2"
              checked={form.oneUE}
              onChange={(e) => set("oneUE", e.target.checked)}
            />
            Require one-UE gate
          </label>
          <Badge variant="secondary">Preflight required</Badge>
          <Badge variant="secondary">Snapshot required</Badge>
          <Badge variant="secondary">Rollback on gate failure</Badge>
        </div>
        {error ? <p className="text-sm text-severity-critical">{error}</p> : null}
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">Cancel</Button>
          </DialogClose>
          <Button
            onClick={submit}
            disabled={
              busy ||
              !form.release ||
              !form.executor ||
              !form.domain ||
              !form.ids ||
              !form.from ||
              !form.to ||
              !form.canary ||
              !form.wave ||
              !form.parallel ||
              !form.interfaces ||
              !form.soak ||
              !form.errorRate ||
              !form.faults ||
              !form.rollback ||
              !form.change
            }
          >
            Create immutable plan
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="space-y-2">
      <Label>{label}</Label>
      {children}
    </div>
  );
}

function ExecutionTable({
  rows,
  loading,
  canWrite,
}: {
  rows: DeploymentExecution[];
  loading: boolean;
  canWrite: boolean;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Deployment executions</CardTitle>
      </CardHeader>
      <CardContent className="p-0">
        {loading ? (
          <Skeleton className="m-4 h-48" />
        ) : rows.length === 0 ? (
          <div className="p-4">
            <EmptyState title="No executions" hint="Approve and execute a deployment plan." />
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Execution</TableHead>
                <TableHead>Plan / release</TableHead>
                <TableHead>Executor</TableHead>
                <TableHead>State</TableHead>
                <TableHead>Updated</TableHead>
                <TableHead className="text-end">Control</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((execution) => (
                <TableRow key={execution.id}>
                  <TableCell>
                    <div className="font-mono text-xs">{execution.id}</div>
                    <div className="font-mono text-xs text-muted-foreground">
                      {execution.externalRef ?? "dispatch pending"}
                    </div>
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {execution.planId}
                    <div className="text-muted-foreground">{execution.manifestId}</div>
                  </TableCell>
                  <TableCell>{execution.executorId}</TableCell>
                  <TableCell>
                    <StatusPill status={execution.state} tone={executionTone(execution.state)} />
                  </TableCell>
                  <TableCell className="text-xs">
                    <Timestamp value={execution.updatedAt} />
                  </TableCell>
                  <TableCell className="text-end">
                    <div className="flex justify-end gap-1">
                      <Evidence execution={execution} />
                      {canWrite ? <ExecutionControls execution={execution} /> : null}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}

function executionTone(state: string): React.ComponentProps<typeof StatusPill>["tone"] {
  if (state === "COMPLETED") return "ok";
  if (["FAILED", "ABORTED", "ROLLING_BACK", "ROLLED_BACK"].includes(state)) return "crit";
  if (state === "PAUSED") return "warn";
  return "info";
}
function Evidence({ execution }: { execution: DeploymentExecution }) {
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button size="sm" variant="ghost">
          Evidence
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{execution.id}</DialogTitle>
          <DialogDescription>
            Append-only orchestration evidence received from {execution.executorId}.
          </DialogDescription>
        </DialogHeader>
        <ol className="max-h-96 space-y-3 overflow-y-auto">
          {execution.events.map((event, index) => (
            <li className="flex gap-3 text-sm" key={`${event.at}-${index}`}>
              <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
              <div>
                <div>{event.message}</div>
                <div className="text-xs text-muted-foreground">
                  {event.target ? `${event.target} · ` : ""}
                  <Timestamp value={event.at} /> · {event.state}
                </div>
              </div>
            </li>
          ))}
        </ol>
      </DialogContent>
    </Dialog>
  );
}
function ExecutionControls({ execution }: { execution: DeploymentExecution }) {
  const query = useQueryClient();
  const terminal = ["COMPLETED", "ROLLED_BACK", "FAILED", "ABORTED"].includes(execution.state);
  const [busy, setBusy] = React.useState(false);
  if (terminal) return null;
  async function act(action: ExecutionAction) {
    setBusy(true);
    try {
      await fetch(`/api/software/executions/${encodeURIComponent(execution.id)}/${action}`, {
        method: "POST",
      });
      await query.invalidateQueries({ queryKey: ["software.executions"] });
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      {execution.state === "PAUSED" ? (
        <Button size="sm" variant="outline" disabled={busy} onClick={() => act("resume")}>
          Resume
        </Button>
      ) : (
        <Button size="sm" variant="outline" disabled={busy} onClick={() => act("pause")}>
          Pause
        </Button>
      )}
      <Button size="sm" variant="outline" disabled={busy} onClick={() => act("rollback")}>
        Rollback
      </Button>
      <Button size="sm" variant="destructive" disabled={busy} onClick={() => act("abort")}>
        Abort
      </Button>
    </>
  );
}
