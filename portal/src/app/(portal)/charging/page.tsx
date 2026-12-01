"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Activity, ListTree, Receipt, Wallet } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { KpiCard } from "@/components/noc/kpi-card";
import { formatDuration, formatNumber, formatPercent } from "@/lib/utils";
import type { MockBillCycle, MockCDR } from "@/lib/mock/charging";
import { StatusPill } from "@/components/common/status-pill";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Timestamp } from "@/components/common/timestamp";

interface SummaryData {
  cycles: MockBillCycle[];
  recentCdrs: MockCDR[];
  balanceCount: number;
}

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["charging.summary"],
    queryFn: async () => (await (await fetch("/api/charging")).json()) as SummaryData,
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Charging"
        subtitle="Prepaid health (Nchf online) + postpaid cycle status (Nchf offline → TMF678)."
      />

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <KpiCard
          title="Online CCR p99"
          query="onlineCcrP99"
          thresholds={{ warn: 0.05, crit: 0.1 }}
          format={(n) => (n === null ? "—" : formatDuration(n))}
          hint="SLO < 100 ms"
        />
        <KpiCard
          title="Online success"
          query="onlineCcrSuccess"
          thresholds={{ warn: 0.995, crit: 0.99, invert: true }}
          format={(n) => (n === null ? "—" : formatPercent(n, 3))}
        />
        <KpiCard
          title="Offline CDR rate"
          query="offlineCdrRate"
          format={(n) => (n === null ? "—" : `${formatNumber(n, { maximumFractionDigits: 0 })} /s`)}
        />
        <Tile icon={<Wallet className="size-4" />} label="Active balances" value={data?.balanceCount ?? 0} href="/charging/balance" loading={isLoading} />
      </section>

      <Card>
        <CardHeader>
          <CardTitle>Bill cycles</CardTitle>
        </CardHeader>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-32" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Cycle</TableHead>
                  <TableHead>Window</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Billed</TableHead>
                  <TableHead>Pending</TableHead>
                  <TableHead>Failed</TableHead>
                  <TableHead>Total</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.cycles ?? []).map((c) => (
                  <TableRow key={c.id}>
                    <TableCell className="font-mono text-xs">{c.id}</TableCell>
                    <TableCell className="text-muted-foreground">
                      {c.cycleStart} → {c.cycleEnd}
                    </TableCell>
                    <TableCell>
                      <StatusPill
                        status={c.state}
                        tone={c.state === "closed" ? "ok" : c.state === "billing" || c.state === "rating" ? "info" : "warn"}
                      />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">{formatNumber(c.accountsBilled)}</TableCell>
                    <TableCell className="font-mono tabular-nums">{c.accountsPending}</TableCell>
                    <TableCell className="font-mono tabular-nums">{c.accountsFailed}</TableCell>
                    <TableCell className="font-mono tabular-nums">{formatNumber(c.total)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Recent CDRs</CardTitle>
        </CardHeader>
        <CardContent className="p-0">
          {isLoading ? (
            <Skeleton className="m-4 h-40" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Type</TableHead>
                  <TableHead>MSISDN</TableHead>
                  <TableHead>Start</TableHead>
                  <TableHead>Duration</TableHead>
                  <TableHead>Bytes (DL/UL)</TableHead>
                  <TableHead>Amount</TableHead>
                  <TableHead>Result</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.recentCdrs ?? []).map((r) => (
                  <TableRow key={r.id}>
                    <TableCell className="font-mono text-xs">{r.id}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{r.recordType}</TableCell>
                    <TableCell className="font-mono text-xs">{r.msisdn}</TableCell>
                    <TableCell>
                      <Timestamp value={r.startTime} />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">{r.duration}s</TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {formatNumber(r.bytesDownlink)} / {formatNumber(r.bytesUplink)}
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {r.ratedAmount.toFixed(4)} {r.currency}
                    </TableCell>
                    <TableCell>
                      <StatusPill
                        status={r.result}
                        tone={r.result === "ok" ? "ok" : r.result === "creditLimitReached" ? "warn" : "crit"}
                      />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
          {!isLoading ? (
            <div className="border-t p-3 text-end text-xs">
              <Link href="/charging/cdr" className="hover:underline">
                View full CDR explorer →
              </Link>
            </div>
          ) : null}
        </CardContent>
      </Card>

      <section className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <NavTile icon={<Activity className="size-4" />} label="CDR explorer" href="/charging/cdr" />
        <NavTile icon={<ListTree className="size-4" />} label="Rating policies" href="/charging/rating" />
        <NavTile icon={<Receipt className="size-4" />} label="Bill cycles" href="/charging/bills" />
      </section>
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

function NavTile({ icon, label, href }: { icon: React.ReactNode; label: string; href: string }) {
  return (
    <Link href={href}>
      <Card className="transition-colors hover:bg-muted/40">
        <CardContent className="flex items-center gap-2 p-4 text-sm">
          {icon}
          {label}
        </CardContent>
      </Card>
    </Link>
  );
}
