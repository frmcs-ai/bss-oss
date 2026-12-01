import { Inbox } from "lucide-react";

export function EmptyState({
  title,
  hint,
}: {
  title: string;
  hint?: string;
}) {
  return (
    <div className="flex flex-col items-center justify-center gap-2 rounded-lg border border-dashed py-12 text-center text-sm text-muted-foreground">
      <Inbox className="size-8 opacity-50" aria-hidden />
      <p className="font-medium text-foreground">{title}</p>
      {hint ? <p>{hint}</p> : null}
    </div>
  );
}
