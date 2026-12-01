"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { MockCDR } from "@/lib/mock/charging";
import { formatNumber } from "@/lib/utils";

export default function Page() {
  const [type, setType] = React.useState<"all" | "online" | "offline">("all");
  const [q, setQ] = React.useState("");

  const { data, isLoading } = useQuery({
    queryKey: ["charging.cdr"],
    queryFn: async () => (await (await fetch("/api/charging?view=cdrs")).json()) as { cdrs: MockCDR[] },
  });

  const filtered = (data?.cdrs ?? []).filter((c) => {
    if (type !== "all" && c.recordType !== type) return false;
    if (q && !c.msisdn.includes(q) && !c.subscriberId.includes(q) && !c.id.includes(q)) return false;
    return true;
  });

  return (
    <div className="space-y-4">
      <PageHeader title="CDR explorer" subtitle="Online + offline charging records. Mocked when no upstream is set." />
      <Card>
        <CardContent className="space-y-3 p-3">
          <div className="flex flex-wrap items-center gap-2">
            <Select value={type} onValueChange={(v) => setType(v as never)}>
              <SelectTrigger className="w-[160px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All types</SelectItem>
                <SelectItem value="online">Online</SelectItem>
                <SelectItem value="offline">Offline</SelectItem>
              </SelectContent>
            </Select>
            <Input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder="MSISDN, subscriber id, CDR id…"
              className="max-w-md"
            />
            <div className="ms-auto text-xs text-muted-foreground">
              {filtered.length} / {(data?.cdrs ?? []).length}
            </div>
          </div>
          {isLoading ? (
            <Skeleton className="h-64" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Type</TableHead>
                  <TableHead>MSISDN</TableHead>
                  <TableHead>Slice</TableHead>
                  <TableHead>Start</TableHead>
                  <TableHead>Duration</TableHead>
                  <TableHead>Bytes DL/UL</TableHead>
                  <TableHead>Amount</TableHead>
                  <TableHead>Result</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filtered.map((c) => (
                  <TableRow key={c.id}>
                    <TableCell className="font-mono text-xs">{c.id}</TableCell>
                    <TableCell className="font-mono text-xs uppercase">{c.recordType}</TableCell>
                    <TableCell className="font-mono text-xs">{c.msisdn}</TableCell>
                    <TableCell className="font-mono text-xs">{c.slice.sst}/{c.slice.sd}</TableCell>
                    <TableCell>
                      <Timestamp value={c.startTime} />
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">{c.duration}s</TableCell>
                    <TableCell className="font-mono tabular-nums">
                      {formatNumber(c.bytesDownlink)} / {formatNumber(c.bytesUplink)}
                    </TableCell>
                    <TableCell className="font-mono tabular-nums">{c.ratedAmount.toFixed(4)} {c.currency}</TableCell>
                    <TableCell>
                      <StatusPill
                        status={c.result}
                        tone={c.result === "ok" ? "ok" : c.result === "creditLimitReached" ? "warn" : "crit"}
                      />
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
