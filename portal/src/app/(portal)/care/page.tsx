"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { Headset, MessageSquareWarning, ReceiptText, ScrollText } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import type { MockTicket } from "@/lib/mock/tickets";
import type { MockOrder } from "@/lib/mock/orders";

export default function Page() {
  const { data: ticketsData } = useQuery({
    queryKey: ["care.tickets"],
    queryFn: async () => (await (await fetch("/api/care/tickets")).json()) as { tickets: MockTicket[] },
  });
  const { data: ordersData } = useQuery({
    queryKey: ["care.orders"],
    queryFn: async () => (await (await fetch("/api/care/orders")).json()) as { orders: MockOrder[] },
  });

  const openTickets = (ticketsData?.tickets ?? []).filter(
    (t) => t.state !== "closed" && t.state !== "resolved",
  );
  const recentOrders = (ordersData?.orders ?? []).slice(0, 5);

  return (
    <div className="space-y-6">
      <PageHeader title="Care" subtitle="Customer service — subscriber 360, tickets, orders, billing." />

      <section className="grid grid-cols-2 gap-4 md:grid-cols-4">
        <Tile icon={<MessageSquareWarning className="size-4" />} label="Open tickets" value={openTickets.length} href="/care/tickets" />
        <Tile
          icon={<ScrollText className="size-4" />}
          label="Active orders"
          value={(ordersData?.orders ?? []).filter((o) => o.state === "inProgress" || o.state === "acknowledged").length}
          href="/care/orders"
        />
        <Tile icon={<ReceiptText className="size-4" />} label="Recent bills" value={5} href="/care/billing" />
        <Tile icon={<Headset className="size-4" />} label="Subscribers" value="12 in cache" href="/care/subscriber" />
      </section>

      <Card>
        <CardHeader>
          <CardTitle>Open tickets</CardTitle>
        </CardHeader>
        <CardContent className="p-0">
          {!ticketsData ? (
            <Skeleton className="m-4 h-40" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Ref</TableHead>
                  <TableHead>Title</TableHead>
                  <TableHead>Severity</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Updated</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {openTickets.slice(0, 8).map((t) => (
                  <TableRow key={t.id}>
                    <TableCell className="font-mono text-xs">{t.ref}</TableCell>
                    <TableCell>
                      <Link href="/care/tickets" className="hover:underline">
                        {t.title}
                      </Link>
                    </TableCell>
                    <TableCell>
                      <StatusPill
                        status={t.severity}
                        tone={t.severity === "critical" ? "crit" : t.severity === "major" ? "warn" : "info"}
                      />
                    </TableCell>
                    <TableCell className="font-mono text-xs uppercase">{t.state}</TableCell>
                    <TableCell>
                      <Timestamp value={t.updatedAt} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Recent orders</CardTitle>
        </CardHeader>
        <CardContent className="p-0">
          {!ordersData ? (
            <Skeleton className="m-4 h-32" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Description</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead>Created</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {recentOrders.map((o) => (
                  <TableRow key={o.id}>
                    <TableCell className="font-mono text-xs">{o.id}</TableCell>
                    <TableCell className="text-muted-foreground">{o.description}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{o.state}</TableCell>
                    <TableCell>
                      <Timestamp value={o.orderDate} />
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
  href,
}: {
  icon: React.ReactNode;
  label: string;
  value: React.ReactNode;
  href: string;
}) {
  return (
    <Link href={href}>
      <Card className="transition-colors hover:bg-muted/40">
        <CardContent className="space-y-1 p-4">
          <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
            {icon}
            {label}
          </div>
          <div className="kpi-num text-2xl font-semibold tabular-nums">{value}</div>
        </CardContent>
      </Card>
    </Link>
  );
}
