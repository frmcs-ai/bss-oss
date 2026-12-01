"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { DefinitionList } from "@/components/common/definition-list";
import { StatusPill } from "@/components/common/status-pill";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Timestamp } from "@/components/common/timestamp";
import type { MockSubscriber } from "@/lib/mock/subscribers";
import type { MockBill } from "@/lib/mock/bills";
import type { MockTicket } from "@/lib/mock/tickets";
import type { MockBalance } from "@/lib/mock/charging";
import type { MockOrder } from "@/lib/mock/orders";
import { formatNumber } from "@/lib/utils";

const STATUS_TONE = {
  active: "ok",
  pending: "info",
  suspended: "warn",
  barred: "crit",
} as const;

interface DetailResponse {
  subscriber: MockSubscriber;
  bills: MockBill[];
  tickets: MockTicket[];
  balances: MockBalance[];
  orders: MockOrder[];
}

export function Subscriber360({ id }: { id: string }) {
  const { data, isLoading, isError, error } = useQuery({
    queryKey: ["subscriber", id],
    queryFn: async () => {
      const res = await fetch(`/api/care/subscribers/${encodeURIComponent(id)}`);
      if (!res.ok) throw new Error(`upstream ${res.status}`);
      return (await res.json()) as DetailResponse;
    },
  });

  if (isLoading) return <Skeleton className="h-96" />;
  if (isError) return <ErrorBanner message={(error as Error).message} />;
  if (!data) return <EmptyState title="No subscriber loaded" />;

  const s = data.subscriber;

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <div className="flex items-start justify-between gap-3">
            <div>
              <CardTitle className="text-xl">{s.name}</CardTitle>
              <p className="font-mono text-xs text-muted-foreground">
                {s.id} · {s.msisdn} · IMSI {s.imsi}
              </p>
            </div>
            <StatusPill status={s.status} tone={STATUS_TONE[s.status] ?? "muted"} />
          </div>
        </CardHeader>
        <CardContent>
          <DefinitionList
            cols={3}
            items={[
              { label: "Email", value: s.email },
              { label: "Plan", value: s.plan, mono: true },
              { label: "Account", value: s.accountId, mono: true },
              { label: "Slice (SST/SD)", value: `${s.slice.sst} / ${s.slice.sd}`, mono: true },
              { label: "Created", value: <Timestamp value={s.createdAt} /> },
              { label: "Last seen", value: <Timestamp value={s.lastSeenAt} /> },
            ]}
          />
        </CardContent>
      </Card>

      <Tabs defaultValue="bills">
        <TabsList>
          <TabsTrigger value="bills">Bills</TabsTrigger>
          <TabsTrigger value="balances">Balances</TabsTrigger>
          <TabsTrigger value="orders">Orders</TabsTrigger>
          <TabsTrigger value="tickets">Tickets</TabsTrigger>
        </TabsList>

        <TabsContent value="bills">
          <Card>
            <CardContent className="p-0">
              {data.bills.length === 0 ? (
                <EmptyState title="No bills" />
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>ID</TableHead>
                      <TableHead>Cycle</TableHead>
                      <TableHead>Total</TableHead>
                      <TableHead>Paid</TableHead>
                      <TableHead>State</TableHead>
                      <TableHead>Due</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {data.bills.map((b) => (
                      <TableRow key={b.id}>
                        <TableCell className="font-mono text-xs">{b.id}</TableCell>
                        <TableCell>
                          <Timestamp value={b.cycleStart} /> → <Timestamp value={b.cycleEnd} />
                        </TableCell>
                        <TableCell className="font-mono tabular-nums">
                          {b.totalAmount.toFixed(2)} {b.currency}
                        </TableCell>
                        <TableCell className="font-mono tabular-nums">
                          {b.paidAmount.toFixed(2)} {b.currency}
                        </TableCell>
                        <TableCell>
                          <StatusPill
                            status={b.state}
                            tone={
                              b.state === "paid"
                                ? "ok"
                                : b.state === "overdue"
                                  ? "crit"
                                  : b.state === "due"
                                    ? "warn"
                                    : "muted"
                            }
                          />
                        </TableCell>
                        <TableCell>
                          <Timestamp value={b.dueDate} />
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="balances">
          <Card>
            <CardContent className="p-0">
              {data.balances.length === 0 ? (
                <EmptyState title="No balances" />
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Bucket</TableHead>
                      <TableHead>Units</TableHead>
                      <TableHead>Policy</TableHead>
                      <TableHead>Valid until</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {data.balances.map((b) => (
                      <TableRow key={b.id}>
                        <TableCell className="font-mono text-xs uppercase">{b.bucket}</TableCell>
                        <TableCell className="font-mono tabular-nums">
                          {formatNumber(b.units)} {b.unitLabel} {b.currency ?? ""}
                        </TableCell>
                        <TableCell className="font-mono text-xs">{b.policyId}</TableCell>
                        <TableCell>
                          <Timestamp value={b.validityEnd} />
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="orders">
          <Card>
            <CardContent className="p-0">
              {data.orders.length === 0 ? (
                <EmptyState title="No orders" />
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>ID</TableHead>
                      <TableHead>State</TableHead>
                      <TableHead>Category</TableHead>
                      <TableHead>Description</TableHead>
                      <TableHead>Created</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {data.orders.map((o) => (
                      <TableRow key={o.id}>
                        <TableCell className="font-mono text-xs">{o.id}</TableCell>
                        <TableCell>
                          <StatusPill status={o.state} tone={orderTone(o.state)} />
                        </TableCell>
                        <TableCell>{o.category}</TableCell>
                        <TableCell className="text-muted-foreground">{o.description}</TableCell>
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
        </TabsContent>

        <TabsContent value="tickets">
          <Card>
            <CardContent className="p-0">
              {data.tickets.length === 0 ? (
                <EmptyState title="No tickets" />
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
                    {data.tickets.map((t) => (
                      <TableRow key={t.id}>
                        <TableCell className="font-mono text-xs">{t.ref}</TableCell>
                        <TableCell>{t.title}</TableCell>
                        <TableCell>
                          <StatusPill status={t.severity} tone={severityTone(t.severity)} />
                        </TableCell>
                        <TableCell>{t.state}</TableCell>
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
        </TabsContent>
      </Tabs>
    </div>
  );
}

function orderTone(s: string): "ok" | "warn" | "crit" | "info" | "muted" {
  if (s === "completed") return "ok";
  if (s === "failed") return "crit";
  if (s === "inProgress") return "info";
  if (s === "pending" || s === "acknowledged") return "warn";
  return "muted";
}

function severityTone(s: string): "ok" | "warn" | "crit" | "info" | "muted" {
  if (s === "critical") return "crit";
  if (s === "major") return "warn";
  if (s === "minor" || s === "warning") return "info";
  return "muted";
}
