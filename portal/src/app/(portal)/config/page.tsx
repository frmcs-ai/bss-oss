"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Blocks, Boxes, Layers, Network } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Badge } from "@/components/ui/badge";
import { NRM_CLASSES, type NrmClass } from "@/lib/nrm/schema";

/**
 * Network configuration home: the TS 28.541 class catalog with live
 * instance counts from the Provisioning MnS (TS 28.532). Config is an
 * OSS responsibility (SA5) — managed objects here, never hand-edited
 * NFs.
 */

interface Counts {
  live: boolean;
  counts: { className: string; count: number; error?: string }[];
}

const GROUPS: { key: NrmClass["group"]; title: string; icon: React.ReactNode; blurb: string }[] = [
  {
    key: "5gc",
    title: "5GC network functions",
    icon: <Network className="size-4" />,
    blurb: "TS 28.541 §5.3 — PLMNs, GUAMIs, TACs, per-slice DNN support.",
  },
  {
    key: "slicing",
    title: "Network slicing",
    icon: <Layers className="size-4" />,
    blurb: "TS 28.541 §6.3 — slice instances, service/slice profiles (GST-aligned SLAs).",
  },
  {
    key: "generic",
    title: "Generic containment",
    icon: <Boxes className="size-4" />,
    blurb: "TS 28.622 — managed elements the functions hang off.",
  },
];

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["config.nrm"],
    queryFn: async () => (await (await fetch("/api/config/nrm")).json()) as Counts,
    refetchInterval: 30_000,
  });
  const countFor = (className: string) =>
    data?.counts.find((c) => c.className === className)?.count;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Network configuration"
        subtitle="TS 28.541 managed objects over the Provisioning MnS (TS 28.532) — the OSS owns configuration, per SA5."
      />
      <div className="flex flex-wrap items-center gap-3">
        <Link href="/config/library">
          <Card className="transition-colors hover:bg-muted/40">
            <CardContent className="flex items-center gap-3 p-3">
              <Blocks className="size-5 text-primary" />
              <div>
                <div className="text-sm font-medium">Building blocks</div>
                <div className="text-xs text-muted-foreground">Define PLMNs &amp; slices once, attach anywhere</div>
              </div>
            </CardContent>
          </Card>
        </Link>
        {data && !data.live ? (
          <span className="rounded bg-severity-major/10 px-2 py-1 text-xs text-severity-major">
            Provisioning MnS unreachable — check mns-northbound
          </span>
        ) : data ? (
          <span className="rounded bg-severity-cleared/10 px-2 py-1 text-xs text-severity-cleared">
            live — mns-northbound ProvMnS
          </span>
        ) : null}
      </div>

      {GROUPS.map((g) => (
        <section key={g.key} className="space-y-3">
          <div>
            <h2 className="flex items-center gap-2 text-lg font-semibold">
              {g.icon}
              {g.title}
            </h2>
            <p className="text-xs text-muted-foreground">{g.blurb}</p>
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            {NRM_CLASSES.filter((c) => c.group === g.key).map((c) => (
              <Link key={c.className} href={`/config/${c.className}`}>
                <Card className="h-full transition-colors hover:bg-muted/40">
                  <CardContent className="space-y-2 p-4">
                    <div className="flex items-center justify-between">
                      <span className="font-mono text-sm font-semibold">{c.className}</span>
                      {isLoading ? (
                        <Skeleton className="h-5 w-8" />
                      ) : (
                        <Badge variant={countFor(c.className) ? "default" : "outline"}>
                          {countFor(c.className) === -1 ? "?" : (countFor(c.className) ?? 0)}
                        </Badge>
                      )}
                    </div>
                    <p className="text-xs text-muted-foreground">{c.description}</p>
                    <p className="font-mono text-[11px] text-muted-foreground/70">{c.specRef}</p>
                  </CardContent>
                </Card>
              </Link>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
