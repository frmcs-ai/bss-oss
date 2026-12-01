import { AlertTriangle } from "lucide-react";

export function ErrorBanner({ message, hint }: { message: string; hint?: string }) {
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded-md border border-destructive/40 bg-destructive/10 p-3 text-sm text-destructive"
    >
      <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
      <div className="space-y-1">
        <p className="font-medium">{message}</p>
        {hint ? <p className="text-destructive/80">{hint}</p> : null}
      </div>
    </div>
  );
}
