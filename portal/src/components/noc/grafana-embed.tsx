"use client";

import { useTheme } from "next-themes";
import { useMemo } from "react";
import { publicEnv } from "@/lib/env";

interface Props {
  dashboardUid: string;
  panelId?: number;
  from?: string;
  to?: string;
  height?: number;
  title?: string;
  /** Extra ?var-X=Y template vars to pass through. */
  vars?: Record<string, string>;
}

/**
 * Embeds a Grafana panel as an iframe. Uses kiosk mode so the panel
 * loads chrome-less; the theme query param follows the portal theme.
 */
export function GrafanaEmbed({
  dashboardUid,
  panelId,
  from = "now-1h",
  to = "now",
  height = 320,
  title,
  vars,
}: Props) {
  const { resolvedTheme } = useTheme();
  const src = useMemo(() => {
    if (!publicEnv.grafanaOrigin) return "";
    const base = publicEnv.grafanaOrigin.replace(/\/$/, "");
    const path = panelId
      ? `/d-solo/${dashboardUid}`
      : `/d/${dashboardUid}`;
    const qs = new URLSearchParams({
      from,
      to,
      kiosk: "tv",
      theme: resolvedTheme === "light" ? "light" : "dark",
    });
    if (panelId) qs.set("panelId", String(panelId));
    if (vars) for (const [k, v] of Object.entries(vars)) qs.set(`var-${k}`, v);
    return `${base}${path}?${qs}`;
  }, [dashboardUid, panelId, from, to, vars, resolvedTheme]);

  if (!src) {
    return (
      <div
        className="grid place-items-center rounded-lg border border-dashed text-sm text-muted-foreground"
        style={{ height }}
      >
        Set NEXT_PUBLIC_GRAFANA_ORIGIN to embed dashboards.
      </div>
    );
  }

  return (
    <iframe
      title={title ?? `Grafana ${dashboardUid}${panelId ? ` panel ${panelId}` : ""}`}
      src={src}
      className="w-full rounded-lg border bg-card"
      style={{ height }}
      loading="lazy"
      sandbox="allow-scripts allow-same-origin"
    />
  );
}
