"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { Search } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Subscriber360 } from "@/components/care/subscriber-360";
import { StatusPill } from "@/components/common/status-pill";
import type { MockSubscriber } from "@/lib/mock/subscribers";
import { cn } from "@/lib/utils";

export default function Page() {
  const [q, setQ] = React.useState("");
  const [selectedId, setSelectedId] = React.useState<string | null>(null);

  const { data, isLoading } = useQuery({
    queryKey: ["care.search", q],
    queryFn: async () => {
      const res = await fetch(`/api/care/subscribers?q=${encodeURIComponent(q)}`);
      return (await res.json()) as { subscribers: MockSubscriber[] };
    },
  });

  React.useEffect(() => {
    if (!selectedId && data?.subscribers?.[0]) setSelectedId(data.subscribers[0].id);
  }, [data, selectedId]);

  return (
    <div className="space-y-4">
      <PageHeader title="Subscriber 360" subtitle="Search any subscriber by name, MSISDN, IMSI, or ID." />

      <div className="grid gap-4 lg:grid-cols-[340px_1fr]">
        <Card>
          <CardContent className="space-y-3 p-3">
            <div className="relative">
              <Search className="pointer-events-none absolute start-2 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                placeholder="Aisha, +15551001001, IMSI…"
                className="ps-8"
                value={q}
                onChange={(e) => setQ(e.target.value)}
              />
            </div>
            <ul className="max-h-[calc(100vh-260px)] space-y-1 overflow-y-auto scrollbar-thin">
              {isLoading ? (
                <li>
                  <Skeleton className="h-20" />
                </li>
              ) : (
                (data?.subscribers ?? []).map((s) => (
                  <li key={s.id}>
                    <button
                      onClick={() => setSelectedId(s.id)}
                      className={cn(
                        "w-full rounded-md border px-3 py-2 text-start text-sm transition-colors",
                        selectedId === s.id
                          ? "border-primary bg-primary/10"
                          : "border-border hover:bg-muted",
                      )}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-medium">{s.name}</span>
                        <StatusPill
                          status={s.status}
                          tone={
                            s.status === "active"
                              ? "ok"
                              : s.status === "barred"
                                ? "crit"
                                : s.status === "suspended"
                                  ? "warn"
                                  : "info"
                          }
                        />
                      </div>
                      <div className="mt-0.5 font-mono text-[11px] text-muted-foreground">
                        {s.msisdn} · {s.plan}
                      </div>
                    </button>
                  </li>
                ))
              )}
            </ul>
          </CardContent>
        </Card>

        <div>
          {selectedId ? (
            <Subscriber360 id={selectedId} />
          ) : (
            <Card>
              <CardContent className="p-12 text-center text-sm text-muted-foreground">
                Select a subscriber on the left.
              </CardContent>
            </Card>
          )}
        </div>
      </div>
    </div>
  );
}
