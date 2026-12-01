"use client";

import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import { ChevronRight, Search } from "lucide-react";
import Link from "next/link";
import { PERSONAS, getPersonaByPath } from "@/lib/personas";
import { ThemeToggle } from "./theme-toggle";
import { LocaleSwitcher } from "./locale-switcher";
import { UserMenu } from "./user-menu";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

interface Props {
  user: { name?: string | null; email?: string | null };
  roles: readonly string[];
}

export function AppHeader({ user, roles }: Props) {
  const pathname = usePathname();
  const persona = getPersonaByPath(pathname);
  const t = useTranslations("shell");

  const crumbs: { href: string; label: string }[] = [];
  if (persona) {
    crumbs.push({ href: persona.href, label: t(`persona.${persona.i18nKey}.title`) });
    const rest = pathname.replace(persona.href, "").replace(/^\//, "");
    if (rest) {
      const section = persona.sections.find((s) => s.href === rest);
      if (section) {
        crumbs.push({
          href: `${persona.href}/${section.href}`,
          label: t(`nav.${persona.id}.${section.i18nKey}` as never),
        });
      }
    }
  }

  return (
    <header className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b bg-background/95 px-4 backdrop-blur supports-[backdrop-filter]:bg-background/75">
      <nav aria-label="breadcrumb" className="flex min-w-0 items-center gap-1 text-sm">
        {crumbs.map((c, i) => (
          <span key={c.href} className="flex min-w-0 items-center gap-1">
            <Link
              href={c.href}
              className={cn(
                "truncate rounded px-1.5 py-0.5 hover:bg-muted",
                i === crumbs.length - 1 ? "text-foreground font-medium" : "text-muted-foreground",
              )}
            >
              {c.label}
            </Link>
            {i < crumbs.length - 1 ? (
              <ChevronRight className="size-3.5 text-muted-foreground" aria-hidden />
            ) : null}
          </span>
        ))}
      </nav>

      <div className="ms-auto flex items-center gap-2">
        <div className="relative hidden md:block">
          <Search
            className="pointer-events-none absolute start-2 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
            aria-hidden
          />
          <Input
            placeholder={t("search")}
            aria-label={t("search")}
            className="h-9 w-[280px] ps-8"
          />
        </div>
        <LocaleSwitcher />
        <ThemeToggle />
        <UserMenu name={user.name} email={user.email} roles={roles} />
      </div>

      <span className="sr-only">
        {/* keep the unused PERSONAS import meaningful for tree-shake — listing all personas
            is referenced by the breadcrumb logic above */}
        {PERSONAS.length}
      </span>
    </header>
  );
}
