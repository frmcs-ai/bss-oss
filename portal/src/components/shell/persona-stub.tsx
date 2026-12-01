import { Sparkles } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { getPersona } from "@/lib/personas";

interface Props {
  personaId: string;
  title: string;
  subtitle?: string;
}

export function PersonaStub({ personaId, title, subtitle }: Props) {
  const persona = getPersona(personaId);
  if (!persona) {
    return (
      <div className="rounded-lg border p-6 text-sm text-muted-foreground">
        Unknown persona: {personaId}
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          {subtitle ? <p className="text-sm text-muted-foreground">{subtitle}</p> : null}
        </div>
        <Badge variant="outline" className="gap-1">
          <Sparkles className="size-3" aria-hidden /> Pending — backend not yet in impl/
        </Badge>
      </header>

      <Card>
        <CardHeader>
          <CardTitle>Sections planned</CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="divide-y">
            {persona.sections.map((s) => (
              <li key={s.href} className="grid grid-cols-1 gap-1 py-3 md:grid-cols-[180px_1fr_auto]">
                <div className="font-mono text-xs uppercase tracking-wide text-muted-foreground">
                  {s.href ? `${persona.href}/${s.href}` : persona.href}
                </div>
                <div className="text-sm">{s.blurb}</div>
                <div className="flex flex-wrap gap-1">
                  {s.standards.map((std) => (
                    <span
                      key={std}
                      className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px]"
                    >
                      {std}
                    </span>
                  ))}
                </div>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Backend dependencies</CardTitle>
        </CardHeader>
        <CardContent>
          <p className="mb-2 text-sm text-muted-foreground">
            This persona lights up when the following components in
            <code className="mx-1 font-mono">../impl/</code> have running services:
          </p>
          <div className="flex flex-wrap gap-1.5">
            {persona.backends.map((b) => (
              <span
                key={b}
                className="rounded-md border border-dashed px-2 py-0.5 font-mono text-xs"
              >
                {b}
              </span>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
