"use client";

import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { DefinitionList } from "@/components/common/definition-list";
import type { MockSliceTemplate } from "@/lib/mock/catalog";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["catalog.slices"],
    queryFn: async () => (await (await fetch("/api/catalog")).json()) as { slices: MockSliceTemplate[] },
  });
  return (
    <div className="space-y-4">
      <PageHeader title="Slice templates" subtitle="TS 28.541 NRM-aligned slice definitions consumed by provisioning-gateway." />
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2 xl:grid-cols-3">
        {isLoading ? (
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-48" />)
        ) : (
          (data?.slices ?? []).map((s) => (
            <Card key={s.id}>
              <CardHeader className="pb-2">
                <CardTitle className="flex items-center justify-between">
                  <span>{s.name}</span>
                  <span className="font-mono text-xs text-muted-foreground">
                    {s.sst} / {s.sd}
                  </span>
                </CardTitle>
                <p className="text-sm text-muted-foreground">{s.description}</p>
              </CardHeader>
              <CardContent>
                <DefinitionList
                  cols={2}
                  items={[
                    { label: "Default AMBR DL", value: s.ambr.dl, mono: true },
                    { label: "Default AMBR UL", value: s.ambr.ul, mono: true },
                    { label: "Default DNNs", value: s.defaultDnns.join(", "), mono: true },
                    { label: "Default QI", value: s.defaultQi, mono: true },
                  ]}
                />
              </CardContent>
            </Card>
          ))
        )}
      </div>
    </div>
  );
}
