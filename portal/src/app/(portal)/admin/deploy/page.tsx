"use client";

import * as React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Boxes, CheckCircle2, Layers, GitPullRequestArrow } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Button } from "@/components/ui/button";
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatNumber } from "@/lib/utils";
import type { NF, SyncStatus, HealthStatus } from "@/lib/nfvo/client";

interface DeploymentsData {
  nfs: NF[];
  canWrite: boolean;
  error?: string;
}

function syncTone(s: SyncStatus): React.ComponentProps<typeof StatusPill>["tone"] {
  return s === "Synced" ? "ok" : s === "OutOfSync" ? "warn" : "muted";
}
function healthTone(s: HealthStatus): React.ComponentProps<typeof StatusPill>["tone"] {
  return s === "Healthy"
    ? "ok"
    : s === "Progressing"
      ? "info"
      : s === "Degraded" || s === "Missing"
        ? "crit"
        : "muted";
}

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["deployments.list"],
    queryFn: async () => (await (await fetch("/api/nf-deployments")).json()) as DeploymentsData,
    refetchInterval: 10_000,
  });

  const nfs = data?.nfs ?? [];
  const canWrite = data?.canWrite ?? false;
  const readyCount = nfs.filter((n) => n.ready === n.desired).length;
  const totalDesired = nfs.reduce((sum, n) => sum + n.desired, 0);
  const outOfSync = nfs.filter((n) => n.syncStatus === "OutOfSync").length;

  return (
    <div className="space-y-6">
      <PageHeader
        title="NF Deployments"
        subtitle="NF rollout status, scaling, Argo sync/rollback."
      />

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <Tile icon={<Boxes className="size-4" />} label="Total NFs" value={nfs.length} loading={isLoading} />
        <Tile icon={<CheckCircle2 className="size-4" />} label="Ready" value={`${readyCount}/${nfs.length}`} loading={isLoading} />
        <Tile icon={<Layers className="size-4" />} label="Desired replicas" value={totalDesired} loading={isLoading} />
        <Tile icon={<GitPullRequestArrow className="size-4" />} label="Out of sync" value={outOfSync} loading={isLoading} />
      </section>

      {data?.error ? <ErrorBanner message="Something went wrong" hint={data.error} /> : null}

      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-64" />
          ) : nfs.length === 0 ? (
            <div className="p-4">
              <EmptyState title="No NFs reported" hint="The nfvo-adapter returned an empty inventory." />
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead>Type</TableHead>
                  <TableHead>Namespace</TableHead>
                  <TableHead className="w-[110px]">Replicas</TableHead>
                  <TableHead className="w-[110px]">Sync</TableHead>
                  <TableHead className="w-[120px]">Health</TableHead>
                  <TableHead className="w-[70px] text-end">Gen</TableHead>
                  <TableHead className="w-[220px] text-end">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {nfs.map((nf) => (
                  <TableRow key={nf.id}>
                    <TableCell className="font-medium">{nf.name}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{nf.nfType}</TableCell>
                    <TableCell className="font-mono text-xs">{nf.namespace}</TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {nf.ready}/{nf.desired}
                    </TableCell>
                    <TableCell>
                      <StatusPill status={nf.syncStatus} tone={syncTone(nf.syncStatus)} />
                    </TableCell>
                    <TableCell>
                      <StatusPill status={nf.healthStatus} tone={healthTone(nf.healthStatus)} />
                    </TableCell>
                    <TableCell className="text-end font-mono tabular-nums text-muted-foreground">
                      {nf.generation}
                    </TableCell>
                    <TableCell className="text-end">
                      {canWrite ? (
                        <div className="flex justify-end gap-1">
                          <ScaleButton nf={nf} />
                          <SyncButton nf={nf} />
                          <RollbackButton nf={nf} />
                        </div>
                      ) : (
                        <span className="text-xs text-muted-foreground">—</span>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function Tile({
  icon,
  label,
  value,
  loading,
}: {
  icon: React.ReactNode;
  label: string;
  value: number | string;
  loading: boolean;
}) {
  return (
    <Card>
      <CardContent className="space-y-1 p-4">
        <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
          {icon}
          {label}
        </div>
        {loading ? (
          <Skeleton className="h-8 w-16" />
        ) : (
          <div className="kpi-num text-2xl font-semibold tabular-nums">
            {typeof value === "number" ? formatNumber(value) : value}
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function useMutate() {
  const qc = useQueryClient();
  return React.useCallback(
    async (body: unknown) => {
      await fetch("/api/nf-deployments", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(body),
      });
      qc.invalidateQueries({ queryKey: ["deployments.list"] });
    },
    [qc],
  );
}

function ScaleButton({ nf }: { nf: NF }) {
  const mutate = useMutate();
  const [open, setOpen] = React.useState(false);
  const [replicas, setReplicas] = React.useState(String(nf.desired));
  const [reason, setReason] = React.useState("");
  const [busy, setBusy] = React.useState(false);

  async function submit() {
    setBusy(true);
    try {
      await mutate({
        action: "scale",
        namespace: nf.namespace,
        name: nf.name,
        replicas: Number(replicas),
        reason,
      });
      setOpen(false);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          Scale
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Scale {nf.name}</DialogTitle>
          <DialogDescription>Set the desired replica count and record a reason.</DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <div className="space-y-2">
            <Label htmlFor="scale-replicas">Replicas</Label>
            <Input
              id="scale-replicas"
              type="number"
              min={0}
              value={replicas}
              onChange={(e) => setReplicas(e.target.value)}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="scale-reason">Reason</Label>
            <Input id="scale-reason" value={reason} onChange={(e) => setReason(e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">Cancel</Button>
          </DialogClose>
          <Button onClick={submit} disabled={busy}>
            Scale
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function SyncButton({ nf }: { nf: NF }) {
  const mutate = useMutate();
  const [open, setOpen] = React.useState(false);
  const [reason, setReason] = React.useState("");
  const [busy, setBusy] = React.useState(false);

  async function submit() {
    setBusy(true);
    try {
      await mutate({ action: "sync", app: nf.argoApp, reason });
      setOpen(false);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          Sync
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Sync {nf.argoApp}</DialogTitle>
          <DialogDescription>Trigger an Argo CD sync for this application.</DialogDescription>
        </DialogHeader>
        <div className="space-y-2">
          <Label htmlFor="sync-reason">Reason</Label>
          <Input id="sync-reason" value={reason} onChange={(e) => setReason(e.target.value)} />
        </div>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">Cancel</Button>
          </DialogClose>
          <Button onClick={submit} disabled={busy}>
            Sync
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function RollbackButton({ nf }: { nf: NF }) {
  const mutate = useMutate();
  const [open, setOpen] = React.useState(false);
  const [revision, setRevision] = React.useState("");
  const [reason, setReason] = React.useState("");
  const [busy, setBusy] = React.useState(false);

  async function submit() {
    setBusy(true);
    try {
      await mutate({
        action: "rollback",
        app: nf.argoApp,
        revision: revision ? Number(revision) : undefined,
        reason,
      });
      setOpen(false);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          Rollback
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Rollback {nf.argoApp}</DialogTitle>
          <DialogDescription>
            Roll back the Argo CD application. Leave the revision blank for the previous one.
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <div className="space-y-2">
            <Label htmlFor="rollback-revision">Revision (optional)</Label>
            <Input
              id="rollback-revision"
              type="number"
              value={revision}
              onChange={(e) => setRevision(e.target.value)}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="rollback-reason">Reason</Label>
            <Input id="rollback-reason" value={reason} onChange={(e) => setReason(e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">Cancel</Button>
          </DialogClose>
          <Button variant="destructive" onClick={submit} disabled={busy}>
            Rollback
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
