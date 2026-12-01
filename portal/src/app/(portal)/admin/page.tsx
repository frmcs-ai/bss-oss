"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Building2, ScrollText, ShieldCheck, Users } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";
import { StatusPill } from "@/components/common/status-pill";
import type { MockAuditEntry, MockTenant } from "@/lib/mock/admin";
import { formatNumber } from "@/lib/utils";

interface SummaryData {
  users: number;
  audit: MockAuditEntry[];
  tenants: MockTenant[];
}

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["admin.summary"],
    queryFn: async () => (await (await fetch("/api/admin")).json()) as SummaryData,
  });

  return (
    <div className="space-y-6">
      <PageHeader title="Admin" subtitle="TMF672 user & role · audit log · tenants." />

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <Tile icon={<Users className="size-4" />} label="Users" value={data?.users ?? 0} href="/admin/users" loading={isLoading} />
        <Tile icon={<ScrollText className="size-4" />} label="Recent audit" value={data?.audit?.length ?? 0} href="/admin/audit" loading={isLoading} />
        <Tile icon={<Building2 className="size-4" />} label="Tenants" value={data?.tenants?.length ?? 0} href="/admin/tenants" loading={isLoading} />
        <Tile icon={<ShieldCheck className="size-4" />} label="RBAC" value="9 roles" href="/admin/users" loading={isLoading} />
      </section>

      <Card>
        <CardHeader>
          <CardTitle>Latest audit events</CardTitle>
        </CardHeader>
        <CardContent className="space-y-1.5">
          {isLoading ? (
            <Skeleton className="h-32" />
          ) : (
            (data?.audit ?? []).map((a) => (
              <div key={a.id} className="flex items-center justify-between gap-3 rounded-md border px-3 py-2 text-sm">
                <div>
                  <div className="font-mono text-xs">
                    <span className="font-medium">{a.action}</span> · {a.target}
                  </div>
                  {a.detail ? <div className="text-xs text-muted-foreground">{a.detail}</div> : null}
                </div>
                <div className="flex items-center gap-2">
                  <StatusPill status={a.outcome} tone={a.outcome === "success" ? "ok" : "crit"} />
                  <span className="text-xs text-muted-foreground">
                    <Timestamp value={a.ts} />
                  </span>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Tenants</CardTitle>
        </CardHeader>
        <CardContent className="space-y-1.5">
          {isLoading ? (
            <Skeleton className="h-24" />
          ) : (
            (data?.tenants ?? []).map((t) => (
              <div key={t.id} className="flex items-center justify-between rounded-md border px-3 py-2 text-sm">
                <div>
                  <div className="font-medium">{t.name}</div>
                  <div className="font-mono text-[11px] uppercase text-muted-foreground">
                    {t.kind} · {t.id}
                  </div>
                </div>
                <div className="flex items-center gap-3 font-mono tabular-nums">
                  <span>{formatNumber(t.subscribers)} subs</span>
                  <StatusPill
                    status={t.status}
                    tone={t.status === "active" ? "ok" : t.status === "onboarding" ? "info" : "warn"}
                  />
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
  value: number | string;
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
