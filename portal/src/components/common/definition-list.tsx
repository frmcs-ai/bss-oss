import * as React from "react";
import { cn } from "@/lib/utils";

interface Item {
  label: string;
  value: React.ReactNode;
  mono?: boolean;
}

export function DefinitionList({
  items,
  cols = 2,
  className,
}: {
  items: Item[];
  cols?: 1 | 2 | 3;
  className?: string;
}) {
  return (
    <dl
      className={cn(
        "grid gap-3",
        cols === 1 && "grid-cols-1",
        cols === 2 && "grid-cols-1 md:grid-cols-2",
        cols === 3 && "grid-cols-1 md:grid-cols-3",
        className,
      )}
    >
      {items.map((it, i) => (
        <div key={i} className="rounded-md border bg-card/40 px-3 py-2">
          <dt className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
            {it.label}
          </dt>
          <dd className={cn("mt-0.5 break-all text-sm", it.mono && "font-mono text-xs")}>
            {it.value ?? <span className="text-muted-foreground">—</span>}
          </dd>
        </div>
      ))}
    </dl>
  );
}
