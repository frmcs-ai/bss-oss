import { Badge } from "@/components/ui/badge";

export type Severity = "critical" | "major" | "minor" | "warning" | "info" | "cleared" | "indeterminate";

const VARIANT: Record<Severity, React.ComponentProps<typeof Badge>["variant"]> = {
  critical: "critical",
  major: "major",
  minor: "minor",
  warning: "warning",
  info: "info",
  cleared: "cleared",
  indeterminate: "secondary",
};

export function SeverityBadge({ severity }: { severity: Severity }) {
  const v = VARIANT[severity] ?? "secondary";
  const pulse = severity === "critical" || severity === "major";
  return (
    <Badge variant={v} className={pulse ? "animate-pulse-severity" : undefined}>
      {severity.toUpperCase()}
    </Badge>
  );
}
