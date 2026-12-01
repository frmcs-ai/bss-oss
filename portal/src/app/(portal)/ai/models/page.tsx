"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/common/status-pill";
import { Timestamp } from "@/components/common/timestamp";
import { DefinitionList } from "@/components/common/definition-list";
import type { MockModel } from "@/lib/mock/ai";
import { cn } from "@/lib/utils";

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["ai.models.full"],
    queryFn: async () => (await (await fetch("/api/ai?view=models")).json()) as { models: MockModel[] },
  });
  const models = data?.models ?? [];
  const [selectedId, setSelectedId] = React.useState<string | null>(null);
  const selected = models.find((m) => m.id === selectedId) ?? models[0];

  return (
    <div className="space-y-4">
      <PageHeader title="Model registry" subtitle="TMF915 model lifecycle + IG1251 canvas per model." />
      <div className="grid gap-4 lg:grid-cols-[320px_1fr]">
        <Card>
          <CardContent className="space-y-1 p-3">
            {isLoading ? (
              <Skeleton className="h-64" />
            ) : (
              models.map((m) => (
                <button
                  key={m.id}
                  onClick={() => setSelectedId(m.id)}
                  className={cn(
                    "w-full rounded-md border px-3 py-2 text-start text-sm transition-colors",
                    (selected?.id ?? null) === m.id
                      ? "border-primary bg-primary/10"
                      : "border-border hover:bg-muted",
                  )}
                >
                  <div className="flex items-center justify-between">
                    <span className="font-medium">{m.name}</span>
                    <StatusPill status={m.stage} tone={m.stage === "production" ? "ok" : m.stage === "staging" ? "info" : "muted"} />
                  </div>
                  <div className="mt-0.5 font-mono text-[11px] uppercase text-muted-foreground">
                    {m.family} · {m.version}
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
              <p className="font-mono text-xs text-muted-foreground">
                {selected.id} · {selected.framework} · owner {selected.owner}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <DefinitionList
                cols={3}
                items={[
                  { label: "Stage", value: <StatusPill status={selected.stage} tone={selected.stage === "production" ? "ok" : selected.stage === "staging" ? "info" : "muted"} /> },
                  { label: "Version", value: selected.version, mono: true },
                  { label: "Family", value: selected.family, mono: true },
                  { label: "Registered", value: <Timestamp value={selected.registeredAt} /> },
                  { label: "Last evaluated", value: <Timestamp value={selected.lastEvaluatedAt} /> },
                  { label: "Drift status", value: <StatusPill status={selected.drift.status} tone={selected.drift.status === "ok" ? "ok" : selected.drift.status === "warn" ? "warn" : "crit"} /> },
                ]}
              />
              <div>
                <h3 className="mb-2 text-sm font-semibold">IG1251 Canvas</h3>
                <DefinitionList
                  cols={1}
                  items={[
                    { label: "Problem", value: selected.ig1251.problem },
                    { label: "Data", value: selected.ig1251.data },
                    { label: "Risk", value: selected.ig1251.risk },
                  ]}
                />
              </div>
            </CardContent>
          </Card>
        ) : null}
      </div>
    </div>
  );
}
