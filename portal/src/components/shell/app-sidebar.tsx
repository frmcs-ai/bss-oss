"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import { PERSONAS, type Persona } from "@/lib/personas";
import { canAccessPersona } from "@/lib/rbac";
import { cn } from "@/lib/utils";
import { Separator } from "@/components/ui/separator";
import { Badge } from "@/components/ui/badge";

interface Props {
  roles: readonly string[];
}

export function AppSidebar({ roles }: Props) {
  const pathname = usePathname();
  const t = useTranslations("shell");

  const visible = PERSONAS.filter((p) => canAccessPersona(roles, p));
  const active = PERSONAS.find((p) => pathname === p.href || pathname.startsWith(p.href + "/"));

  return (
    <aside
      aria-label="primary"
      className="hidden h-svh w-64 shrink-0 flex-col border-e bg-sidebar text-sidebar-foreground md:flex"
    >
      <div className="px-4 py-4">
        <Link href="/noc" className="flex items-center gap-2">
          <Logo />
          <div className="flex flex-col">
            <span className="text-sm font-semibold">{t("persona.noc.title")}</span>
            <span className="text-xs text-sidebar-foreground/70">{t("persona.noc.subtitle")}</span>
          </div>
        </Link>
      </div>
      <Separator className="bg-sidebar-border" />
      <nav className="flex-1 overflow-y-auto px-2 py-3 scrollbar-thin">
        <ul className="space-y-0.5">
          {visible.map((p) => (
            <PersonaItem
              key={p.id}
              persona={p}
              active={active?.id === p.id}
              pathname={pathname}
            />
          ))}
        </ul>
      </nav>
      <div className="px-3 py-3 text-xs text-sidebar-foreground/70">
        <span className="font-mono">mmt-bss-oss</span>
      </div>
    </aside>
  );
}

function PersonaItem({
  persona,
  active,
  pathname,
}: {
  persona: Persona;
  active: boolean;
  pathname: string;
}) {
  const t = useTranslations("shell");
  const Icon = persona.icon;
  return (
    <li>
      <Link
        href={persona.href}
        className={cn(
          "group flex items-center justify-between rounded-md px-2 py-2 text-sm transition-colors",
          active
            ? "bg-sidebar-accent text-sidebar-accent-foreground"
            : "hover:bg-sidebar-accent/40",
        )}
      >
        <span className="flex items-center gap-2">
          <Icon className="size-4 shrink-0" aria-hidden />
          <span>{t(`persona.${persona.i18nKey}.title`)}</span>
        </span>
        {persona.status === "pending" ? (
          <Badge
            variant="outline"
            aria-label="pending"
            className="border-sidebar-border text-[10px] text-sidebar-foreground/70"
          >
            <span aria-hidden>•</span>
          </Badge>
        ) : null}
      </Link>
      {active ? (
        <ul className="mb-2 ms-7 mt-1 space-y-0.5 border-s border-sidebar-border ps-3">
          {persona.sections.map((s) => {
            const href = s.href ? `${persona.href}/${s.href}` : persona.href;
            const isCurrent = pathname === href;
            return (
              <li key={s.href || "_"}>
                <Link
                  href={href}
                  className={cn(
                    "block rounded-md px-2 py-1 text-xs transition-colors",
                    isCurrent
                      ? "bg-sidebar-accent text-sidebar-accent-foreground"
                      : "text-sidebar-foreground/85 hover:bg-sidebar-accent/40",
                  )}
                >
                  {t(`nav.${persona.id}.${s.i18nKey}` as never)}
                </Link>
              </li>
            );
          })}
        </ul>
      ) : null}
    </li>
  );
}

function Logo() {
  return (
    <span
      aria-hidden
      className="grid size-8 place-items-center rounded-md bg-sidebar-accent text-sidebar-accent-foreground"
    >
      <svg viewBox="0 0 16 16" width="18" height="18" fill="currentColor" aria-hidden>
        <path d="M2 2h5v5H2V2zm7 0h5v5H9V2zM2 9h5v5H2V9zm9 0a3 3 0 1 1 0 6 3 3 0 0 1 0-6z" />
      </svg>
    </span>
  );
}
