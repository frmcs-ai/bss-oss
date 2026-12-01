"use client";

import { useEffect, useState } from "react";
import { relativeTime } from "@/lib/utils";

/**
 * Renders absolute time but with a relative tooltip that refreshes
 * every 30s. Operators want both forms — absolute for the audit
 * trail, relative for "how fresh is this".
 */
export function Timestamp({ value }: { value: string | number | Date | undefined | null }) {
  const [, force] = useState(0);
  useEffect(() => {
    const id = setInterval(() => force((x) => x + 1), 30_000);
    return () => clearInterval(id);
  }, []);

  if (value === undefined || value === null) return <span className="text-muted-foreground">—</span>;
  const date = typeof value === "object" ? value : new Date(value);
  if (isNaN(date.getTime())) return <span className="text-muted-foreground">—</span>;

  const iso = date.toISOString();
  return (
    <time dateTime={iso} title={iso} className="tabular-nums">
      {relativeTime(date)}
    </time>
  );
}
