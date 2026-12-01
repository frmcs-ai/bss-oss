"use client";

import { useEffect, useState } from "react";
import { useTheme } from "next-themes";
import { useTranslations } from "next-intl";
import { Monitor, Moon, Sun, Contrast } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

export function ThemeToggle() {
  const { theme, setTheme } = useTheme();
  const t = useTranslations("shell");

  // next-themes resolves `theme` only on the client, so the icon must not
  // depend on it during the first render — otherwise SSR (Monitor) and the
  // hydrated client (e.g. Moon) mismatch and React warns. Render the stable
  // Monitor icon until mounted, then switch to the real one.
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);

  const Icon = !mounted
    ? Monitor
    : theme === "dark"
      ? Moon
      : theme === "hc"
        ? Contrast
        : theme === "light"
          ? Sun
          : Monitor;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={t("themeToggle")}>
          <Icon className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={() => setTheme("light")}>
          <Sun className="size-4" /> {t("themeLight")}
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => setTheme("dark")}>
          <Moon className="size-4" /> {t("themeDark")}
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => setTheme("hc")}>
          <Contrast className="size-4" /> {t("themeHc")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
