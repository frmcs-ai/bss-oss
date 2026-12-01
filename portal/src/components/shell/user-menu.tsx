"use client";

import { signOut } from "next-auth/react";
import { LogOut, User } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

interface Props {
  name?: string | null;
  email?: string | null;
  roles: readonly string[];
}

export function UserMenu({ name, email, roles }: Props) {
  const t = useTranslations("shell");
  const initials = (name ?? email ?? "?").slice(0, 2).toUpperCase();

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" className="h-9 gap-2 px-2">
          <span className="grid size-7 place-items-center rounded-full bg-accent text-accent-foreground text-xs font-semibold">
            {initials}
          </span>
          <span className="hidden text-sm md:inline">{name ?? email}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        <DropdownMenuLabel>{t("signedInAs", { name: name ?? email ?? "—" })}</DropdownMenuLabel>
        <DropdownMenuSeparator />
        <div className="px-2 py-1.5 text-xs text-muted-foreground">
          <div className="font-medium">Roles</div>
          <div className="mt-1 flex flex-wrap gap-1">
            {roles.length === 0 ? (
              <span className="text-muted-foreground">—</span>
            ) : (
              roles.map((r) => (
                <span key={r} className="rounded bg-muted px-1.5 py-0.5 font-mono">
                  {r}
                </span>
              ))
            )}
          </div>
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => void signOut({ redirectTo: "/sign-in" })}>
          <LogOut className="size-4" /> {t("signOut")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function GuestMenu() {
  return (
    <Button variant="ghost" className="gap-2" disabled>
      <User className="size-4" />
      Guest
    </Button>
  );
}
