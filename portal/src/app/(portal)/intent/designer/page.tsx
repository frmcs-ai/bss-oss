"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import { DefinitionList } from "@/components/common/definition-list";
import type { MockIntent } from "@/lib/mock/intents";
import { cn } from "@/lib/utils";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["intents.designer"],
    queryFn: async () => (await (await fetch("/api/intent")).json()) as { intents: MockIntent[] },
  });
  const intents = data?.intents ?? [];
  const [selectedId, setSelectedId] = React.useState<string | null>(null);
  const selected = intents.find((i) => i.id === selectedId) ?? intents[0];

  return (
    <div className="space-y-4">
      <PageHeader title="Designer" subtitle="Inspect intent expressions and live KPIs." />
      <div className="grid gap-4 lg:grid-cols-[320px_1fr]">
        <Card>
          <CardContent className="space-y-1 p-3">
            {isLoading ? (
              <Skeleton className="h-64" />
            ) : (
              intents.map((it) => (
                <button
                  key={it.id}
                  onClick={() => setSelectedId(it.id)}
                  className={cn(
                    "w-full rounded-md border px-3 py-2 text-start text-sm transition-colors",
                    (selected?.id ?? null) === it.id
                      ? "border-primary bg-primary/10"
                      : "border-border hover:bg-muted",
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-medium">{it.name}</span>
                    <StatusPill status={it.state} tone={it.state === "fulfilled" ? "ok" : it.state === "conflict" ? "crit" : "info"} />
                  </div>
                  <div className="mt-0.5 font-mono text-[11px] uppercase text-muted-foreground">
                    {it.owner}
                  </div>
                </button>
              ))
            )}
          </CardContent>
        </Card>

        {selected ? (
          <Card>
            <CardHeader>
              <CardTitle className="text-xl">{selected.name}</CardTitle>
              <p className="text-sm text-muted-foreground">{selected.description}</p>
            </CardHeader>
            <CardContent className="space-y-3">
              <DefinitionList
                cols={2}
                items={[
                  { label: "Owner", value: selected.owner.toUpperCase(), mono: true },
                  { label: "State", value: <StatusPill status={selected.state} tone={selected.state === "fulfilled" ? "ok" : selected.state === "conflict" ? "crit" : "info"} /> },
                  { label: "Created", value: <Timestamp value={selected.createdAt} /> },
                  { label: "Updated", value: <Timestamp value={selected.updatedAt} /> },
                  ...(selected.targetSlice
                    ? [{ label: "Target slice", value: `${selected.targetSlice.sst} / ${selected.targetSlice.sd}`, mono: true }]
                    : []),
                ]}
              />
              <pre className="overflow-x-auto rounded-md border bg-card p-3 font-mono text-xs leading-relaxed">
                {selected.expression}
              </pre>
              {selected.kpis?.length ? (
                <div>
                  <h3 className="mb-2 text-sm font-semibold">Live KPIs</h3>
                  <ul className="space-y-1 text-sm">
                    {selected.kpis.map((k, i) => (
                      <li key={i} className="flex items-center justify-between rounded border px-2 py-1">
                        <span>{k.name}</span>
                        <span className="font-mono text-xs">
                          target {k.target} · now {k.current}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}
              {selected.conflictsWith?.length ? (
                <div className="rounded-md border border-severity-critical/40 bg-severity-critical/10 p-3 text-sm">
                  Conflicts with{" "}
                  {selected.conflictsWith.map((c) => (
                    <span key={c} className="ms-1 font-mono">
                      {c}
                    </span>
                  ))}
                </div>
              ) : null}
            </CardContent>
          </Card>
        ) : null}
      </div>
    </div>
  );
}
