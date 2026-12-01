"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Activity, AlertOctagon, CreditCard, KanbanSquare, ListChecks, ShieldCheck, UserPlus, Users } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";
import { StatusPill } from "@/components/common/status-pill";
import type { MockOrder } from "@/lib/mock/orders";
import type { MockActivation, MockDriftRecord } from "@/lib/mock/provisioning";

interface PvData {
  live?: boolean;
  liveError?: string;
  canWrite?: boolean;
  orders: MockOrder[];
  activations: MockActivation[];
  drift: MockDriftRecord[];
}

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["pv"],
    queryFn: async () => (await (await fetch("/api/provisioning")).json()) as PvData,
  });

  const orders = data?.orders ?? [];
  const activations = data?.activations ?? [];
  const drift = data?.drift ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Provisioning"
        subtitle="From TMF622 order to Nudr/Nudm write — pipeline, activation drill-down, drift."
      />

      <div className="flex items-center gap-3">
        <Link href="/provisioning/new">
          <Button size="sm" disabled={data ? !data.canWrite : false}>
            <UserPlus className="size-4" /> Provision subscriber
          </Button>
        </Link>
        <Link href="/provisioning/bulk">
          <Button size="sm" variant="outline" disabled={data ? !data.canWrite : false}>
            <Users className="size-4" /> Bulk provision
          </Button>
        </Link>
        <Link href="/provisioning/policy">
          <Button size="sm" variant="outline" disabled={data ? !data.canWrite : false}>
            <ShieldCheck className="size-4" /> Provision policy
          </Button>
        </Link>
        <Link href="/provisioning/sim">
          <Button size="sm" variant="outline" disabled={data ? !data.canWrite : false}>
            <CreditCard className="size-4" /> SIM / eSIM
          </Button>
        </Link>
        {data && !data.live ? (
          <span className="rounded bg-severity-major/10 px-2 py-1 text-xs text-severity-major">
            gateway unreachable — showing demo data{data.liveError ? ` (${data.liveError})` : ""}
          </span>
        ) : null}
        {data?.live ? (
          <span className="rounded bg-severity-cleared/10 px-2 py-1 text-xs text-severity-cleared">
            live — provisioning-gateway
          </span>
        ) : null}
      </div>

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <Tile icon={<KanbanSquare className="size-4" />} label="Orders in flight" value={orders.filter((o) => o.state === "inProgress" || o.state === "acknowledged" || o.state === "pending").length} href="/provisioning/orders" loading={isLoading} />
        <Tile icon={<ListChecks className="size-4" />} label="Activations" value={activations.length} href="/provisioning/activations" loading={isLoading} />
        <Tile icon={<AlertOctagon className="size-4" />} label="Drift records" value={drift.filter((d) => d.resolution === "pending").length} href="/provisioning/drift" loading={isLoading} />
        <Tile icon={<Activity className="size-4" />} label="Failed activations" value={activations.filter((a) => a.state === "failed").length} href="/provisioning/activations" loading={isLoading} />
      </section>

      <Card>
        <CardHeader>
          <CardTitle>Recent activations</CardTitle>
        </CardHeader>
        <CardContent className="space-y-2">
          {isLoading ? (
            <Skeleton className="h-32" />
          ) : (
            activations.slice(0, 5).map((a) => (
              <div key={a.id} className="rounded-md border p-3 text-sm">
                <div className="flex items-center justify-between">
                  <div className="font-mono text-xs">{a.id}</div>
                  <StatusPill
                    status={a.state}
                    tone={
                      a.state === "completed"
                        ? "ok"
                        : a.state === "failed"
                          ? "crit"
                          : a.state === "writing"
                            ? "info"
                            : "warn"
                    }
                  />
                </div>
                <div className="mt-1 font-mono text-xs text-muted-foreground">
                  {a.ueId} · order {a.orderId}
                </div>
                <div className="mt-1 text-xs text-muted-foreground">
                  started <Timestamp value={a.startedAt} />
                  {a.errorCode ? ` · error ${a.errorCode}` : ""}
                </div>
              </div>
            ))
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
  href,
  loading,
}: {
  icon: React.ReactNode;
  label: string;
  value: number;
  href: string;
  loading: boolean;
}) {
  return (
    <Link href={href}>
      <Card className="transition-colors hover:bg-muted/40">
        <CardContent className="space-y-1 p-4">
          <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
            {icon}
            {label}
          </div>
          {loading ? <Skeleton className="h-8 w-16" /> : <div className="kpi-num text-2xl font-semibold tabular-nums">{value}</div>}
        </CardContent>
      </Card>
    </Link>
  );
}
