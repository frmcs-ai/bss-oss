"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";
import { StatusPill } from "@/components/common/status-pill";
import type { MockOrder, OrderState } from "@/lib/mock/orders";

const COLUMNS: { state: OrderState; label: string; tone: "info" | "warn" | "ok" | "crit" | "muted" }[] = [
  { state: "acknowledged", label: "Acknowledged", tone: "info" },
  { state: "inProgress", label: "In progress", tone: "warn" },
  { state: "pending", label: "Pending", tone: "warn" },
  { state: "completed", label: "Completed", tone: "ok" },
  { state: "failed", label: "Failed", tone: "crit" },
];

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["pv.orders"],
    queryFn: async () => (await (await fetch("/api/provisioning")).json()) as { orders: MockOrder[] },
  });

  const orders = data?.orders ?? [];

  return (
    <div className="space-y-4">
      <PageHeader title="Order pipeline" subtitle="TMF622 → TMF641 → TMF664 lifecycle, grouped by state." />
      <div className="grid gap-3 lg:grid-cols-5">
        {COLUMNS.map((c) => (
          <Card key={c.state}>
            <CardContent className="space-y-2 p-3">
              <div className="flex items-center justify-between">
                <StatusPill status={c.label} tone={c.tone} />
                <span className="font-mono text-xs text-muted-foreground">
                  {orders.filter((o) => o.state === c.state).length}
                </span>
              </div>
              <div className="space-y-2">
                {isLoading ? (
                  <Skeleton className="h-20" />
                ) : (
                  orders
                    .filter((o) => o.state === c.state)
                    .map((o) => (
                      <div key={o.id} className="rounded-md border p-2 text-xs">
                        <div className="flex items-center justify-between">
                          <span className="font-mono">{o.id}</span>
                          <span className="text-muted-foreground">
                            <Timestamp value={o.orderDate} />
                          </span>
                        </div>
                        <div className="mt-1 text-foreground">{o.description}</div>
                        <div className="mt-0.5 font-mono text-[10px] uppercase text-muted-foreground">
                          {o.channel} · {o.category}
                        </div>
                      </div>
                    ))
                )}
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}
