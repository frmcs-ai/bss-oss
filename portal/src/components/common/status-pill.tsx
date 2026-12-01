import { cn } from "@/lib/utils";

interface Props {
  status: string;
  tone?: "ok" | "warn" | "crit" | "info" | "muted";
}

const TONE_CLASS: Record<NonNullable<Props["tone"]>, string> = {
  ok: "bg-severity-cleared/15 text-severity-cleared",
  warn: "bg-severity-minor/15 text-severity-minor",
  crit: "bg-severity-critical/15 text-severity-critical",
  info: "bg-severity-info/15 text-severity-info",
  muted: "bg-muted text-muted-foreground",
};

export function StatusPill({ status, tone = "muted" }: Props) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded px-1.5 py-0.5 text-[11px] font-medium uppercase tracking-wide",
        TONE_CLASS[tone],
      )}
    >
      {status}
    </span>
  );
}
