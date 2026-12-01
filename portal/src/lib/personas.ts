import {
  Activity,
  Boxes,
  Brain,
  CircleDollarSign,
  Headset,
  LayoutGrid,
  Settings,
  SlidersHorizontal,
  Sparkles,
  Telescope,
  TerminalSquare,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";

/**
 * Persona = an operator role's view of the BSS/OSS stack. The
 * sidebar, breadcrumbs, and persona switcher all read from here, so
 * adding a route is one edit. `status: 'live'` personas have working
 * pages; `status: 'pending'` personas have stub landing pages that
 * explain what ships when their backend in ../impl/ materialises.
 */
export type PersonaStatus = "live" | "pending";

export interface PersonaSection {
  /** Sub-route under the persona, e.g. "alarms" → /noc/alarms */
  href: string;
  /** Translation key under shell.nav.{personaId}.{sectionId} */
  i18nKey: string;
  /** What ships here (used by stub pages when section isn't built). */
  blurb: string;
  /** TMF / 3GPP / CAMARA refs that anchor this section. */
  standards: string[];
  /** Optional section-scoped roles (narrower than the persona's). */
  roles?: readonly string[];
  /** Optional section-scoped backend dependencies. */
  backends?: readonly string[];
}

export interface Persona {
  id: string;
  href: string;
  icon: LucideIcon;
  status: PersonaStatus;
  /** Required role(s); the user needs at least one (or `admin`). */
  roles: readonly string[];
  /** Title key under shell.persona.{id}.title */
  i18nKey: string;
  /** Backend dependencies the persona needs to be fully usable. */
  backends: readonly string[];
  sections: readonly PersonaSection[];
}

export const PERSONAS: readonly Persona[] = [
  {
    id: "noc",
    href: "/noc",
    icon: Activity,
    status: "live",
    roles: ["noc.operator", "noc.engineer"],
    i18nKey: "noc",
    backends: ["prometheus", "mns-northbound", "tmf688", "tmf656", "tmf657", "tmf653"],
    sections: [
      {
        href: "",
        i18nKey: "overview",
        blurb: "Live alarms, KPI summary, slice health at a glance.",
        standards: ["TS 28.554", "TS 28.545", "TMF688"],
      },
      {
        href: "alarms",
        i18nKey: "alarms",
        blurb: "Real-time alarm table, ack/clear, drill-down to probable cause.",
        standards: ["TS 28.545", "TS 28.532", "TMF688"],
      },
      {
        href: "performance",
        i18nKey: "performance",
        blurb: "KPI grid + embedded Grafana — per-NF and end-to-end.",
        standards: ["TS 28.552", "TS 28.554"],
      },
      {
        href: "slices",
        i18nKey: "slices",
        blurb: "Per-S-NSSAI health: subscribers, sessions, throughput.",
        standards: ["TS 28.541", "TS 28.554"],
      },
      {
        href: "sessions",
        i18nKey: "sessions",
        blurb: "Live PDU sessions + the UPF's installed PFCP rules (PDR/FAR/QER/URR).",
        standards: ["TS 29.244"],
        backends: ["upf"],
      },
      {
        href: "observability",
        i18nKey: "observability",
        blurb:
          "OpenTelemetry distributed traces across the BSS/OSS estate — span waterfalls, a service map (RED + call edges), and an AI root-cause copilot that grounds on the deterministic trace analysis.",
        standards: ["OpenTelemetry", "W3C Trace Context", "TS 28.104", "TS 28.552"],
        backends: ["obs-ai"],
      },
      {
        href: "topology",
        i18nKey: "topology",
        blurb: "NF grid showing live state pulled from the NRF + NRM.",
        standards: ["TS 28.541"],
      },
      {
        href: "tests",
        i18nKey: "tests",
        blurb: "Run + review service tests on demand.",
        standards: ["TMF653"],
      },
      {
        href: "problems",
        i18nKey: "problems",
        blurb: "Service problem console with quality correlation.",
        standards: ["TMF656", "TMF657"],
      },
    ],
  },
  {
    id: "care",
    href: "/care",
    icon: Headset,
    status: "live",
    roles: ["care.agent", "care.supervisor"],
    i18nKey: "care",
    backends: ["tmf632", "tmf666", "tmf672", "tmf678", "tmf635", "tmf725"],
    sections: [
      { href: "", i18nKey: "overview", blurb: "Subscriber 360 search + recent tickets.", standards: ["TMF632", "TMF666"] },
      { href: "subscriber", i18nKey: "subscriber", blurb: "Account + active services + bills + balance + tickets.", standards: ["TMF632", "TMF666", "TMF678", "TMF654"] },
      { href: "tickets", i18nKey: "tickets", blurb: "Trouble ticket workspace.", standards: ["TMF725"] },
      { href: "orders", i18nKey: "orders", blurb: "Order status lookup.", standards: ["TMF622"] },
      { href: "billing", i18nKey: "billing", blurb: "Bill inquiry, usage drill-down, adjustments.", standards: ["TMF678", "TMF635", "TMF654"] },
    ],
  },
  {
    id: "catalog",
    href: "/catalog",
    icon: LayoutGrid,
    status: "live",
    roles: ["catalog.designer"],
    i18nKey: "catalog",
    backends: ["tmf620", "tmf633", "tmf634"],
    sections: [
      { href: "", i18nKey: "overview", blurb: "Catalog summary across product/service/resource.", standards: ["TMF620", "TMF633", "TMF634"] },
      { href: "product", i18nKey: "product", blurb: "Product offerings, specs, prices.", standards: ["TMF620"] },
      { href: "service", i18nKey: "service", blurb: "Service catalog mapped to products.", standards: ["TMF633"] },
      { href: "resource", i18nKey: "resource", blurb: "Resource catalog mapped to services.", standards: ["TMF634"] },
      { href: "slice", i18nKey: "slice", blurb: "Slice template designer (S-NSSAI, AMBR, DNN).", standards: ["TS 28.541", "TS 23.501"] },
      { href: "charging", i18nKey: "charging", blurb: "Charging policy designer — rates, grants, thresholds.", standards: ["TS 32.290", "TS 32.291"] },
    ],
  },
  {
    id: "provisioning",
    href: "/provisioning",
    icon: Boxes,
    status: "live",
    roles: ["noc.engineer", "care.supervisor"],
    i18nKey: "provisioning",
    backends: ["provisioning-gateway", "tmf622", "tmf641", "tmf664"],
    sections: [
      { href: "", i18nKey: "overview", blurb: "Active orders + activation pipeline.", standards: ["TMF622", "TMF641"] },
      { href: "orders", i18nKey: "orders", blurb: "Order pipeline view.", standards: ["TMF622"] },
      { href: "activations", i18nKey: "activations", blurb: "TMF664 activation drill-down.", standards: ["TMF664"] },
      { href: "drift", i18nKey: "drift", blurb: "TMF638 ↔ Nudr drift dashboard.", standards: ["TMF638", "TS 29.504"] },
    ],
  },
  {
    id: "charging",
    href: "/charging",
    icon: CircleDollarSign,
    status: "live",
    roles: ["billing.ops"],
    i18nKey: "charging",
    backends: ["charging-mediation", "tmf635", "tmf654", "tmf677", "tmf678"],
    sections: [
      { href: "", i18nKey: "overview", blurb: "Real-time prepaid health + postpaid cycle status.", standards: ["TS 32.290", "TS 32.291"] },
      { href: "cdr", i18nKey: "cdr", blurb: "CDR explorer (online + offline).", standards: ["TS 32.298"] },
      { href: "balance", i18nKey: "balance", blurb: "Prepay balance management.", standards: ["TMF654"] },
      { href: "rating", i18nKey: "rating", blurb: "Rating policy viewer (read-only — designer is in Catalog).", standards: ["TMF620"] },
      { href: "bills", i18nKey: "bills", blurb: "Postpaid bill cycle status.", standards: ["TMF678"] },
    ],
  },
  {
    id: "intent",
    href: "/intent",
    icon: Telescope,
    status: "live",
    roles: ["intent.designer"],
    i18nKey: "intent",
    backends: ["tmf921"],
    sections: [
      { href: "", i18nKey: "overview", blurb: "Intent lifecycle.", standards: ["TMF921"] },
      {
        href: "copilot",
        i18nKey: "copilot",
        blurb: "Natural-language goal → grounded TS 28.312 intent, propose-then-apply.",
        standards: ["TMF921", "TS 28.312", "GenAI"],
        roles: ["intent.designer", "noc.engineer"],
        backends: ["intent-oss", "llm"],
      },
      {
        href: "assurance",
        i18nKey: "assurance",
        blurb: "Intent health + L3 remediation advisor: breach → grounded corrective reconfig.",
        standards: ["TMF921", "TS 28.535", "ZSM 009-2"],
        roles: ["intent.designer", "noc.engineer"],
        backends: ["intent-oss", "mns-northbound", "llm"],
      },
      { href: "designer", i18nKey: "designer", blurb: "Create / edit intents.", standards: ["TMF921"] },
      { href: "conflicts", i18nKey: "conflicts", blurb: "Conflict viewer.", standards: ["TMF921"] },
      { href: "trace", i18nKey: "trace", blurb: "Intent → service translation trace.", standards: ["TMF921", "IG1253"] },
    ],
  },
  {
    id: "ai",
    href: "/ai",
    icon: Brain,
    status: "live",
    roles: ["ai.engineer"],
    i18nKey: "ai",
    backends: ["tmf915", "ts28105"],
    sections: [
      { href: "", i18nKey: "overview", blurb: "Model registry summary.", standards: ["TMF915", "TS 28.105"] },
      { href: "models", i18nKey: "models", blurb: "Model registry + canvases.", standards: ["TMF915", "IG1251"] },
      { href: "training", i18nKey: "training", blurb: "Training jobs.", standards: ["TMF915", "TS 28.105"] },
      { href: "inference", i18nKey: "inference", blurb: "Inference endpoints.", standards: ["TMF915"] },
      { href: "drift", i18nKey: "drift", blurb: "Drift + safety monitoring.", standards: ["TMF915", "NIST AI RMF"] },
    ],
  },
  {
    id: "config",
    href: "/config",
    icon: SlidersHorizontal,
    status: "live",
    roles: ["noc.engineer"],
    i18nKey: "config",
    backends: ["mns-northbound"],
    sections: [
      {
        href: "",
        i18nKey: "overview",
        blurb:
          "Network configuration via the Provisioning MnS — 5GC NF functions, network slices, " +
          "and slice subnets as TS 28.541 managed objects.",
        standards: ["TS 28.532", "TS 28.541", "TS 28.622"],
      },
    ],
  },
  {
    id: "cli",
    href: "/cli",
    icon: TerminalSquare,
    status: "live",
    roles: ["noc.engineer"],
    i18nKey: "cli",
    backends: ["provisioning-gateway", "mns-northbound", "intent-oss", "nfvo-adapter"],
    sections: [
      {
        href: "",
        i18nKey: "console",
        blurb: "A CLI over the live BSS/OSS APIs — provision, configure, intent, assure, by typing.",
        standards: ["TMF", "3GPP SA5"],
      },
    ],
  },
  {
    id: "admin",
    href: "/admin",
    icon: Settings,
    status: "live",
    roles: ["admin"],
    i18nKey: "admin",
    backends: ["tmf672", "audit", "nfvo-adapter", "argo-cd"],
    sections: [
      { href: "", i18nKey: "overview", blurb: "Tenant + RBAC overview.", standards: ["TMF672"] },
      { href: "users", i18nKey: "users", blurb: "User + role management.", standards: ["TMF672"] },
      { href: "audit", i18nKey: "audit", blurb: "Audit log explorer.", standards: ["TMF688"] },
      { href: "tenants", i18nKey: "tenants", blurb: "Tenant configuration.", standards: ["ODA"] },
      {
        href: "deploy",
        i18nKey: "deployments",
        blurb: "NF rollout status, scaling, Argo sync/rollback.",
        standards: ["ETSI SOL 005", "TMF638", "Argo CD"],
        roles: ["admin", "noc.engineer"],
        backends: ["nfvo-adapter", "argo-cd", "mns-northbound"],
      },
      {
        href: "infrastructure",
        i18nKey: "infrastructure",
        blurb:
          "Deploy 5G core bench combinations — data-plane (socket vs DPDK PMD) × resilience (monolithic vs stateless CNF, single/multi node).",
        standards: ["ETSI NFV", "Argo CD", "TS 29.598"],
        roles: ["admin", "noc.engineer"],
        backends: ["nfvo-adapter", "argo-cd", "core-config"],
      },
      {
        href: "software",
        i18nKey: "software",
        blurb:
          "Immutable signed releases, approved deployment plans, SMO/GitOps execution evidence, and controlled rollback without overwriting element configuration.",
        standards: ["ETSI NFV SOL003", "ETSI NFV SOL005", "TMF652", "TMF653"],
        roles: ["admin", "noc.engineer"],
        backends: ["swlcm"],
      },
    ],
  },
] as const;

export function getPersona(id: string): Persona | undefined {
  return PERSONAS.find((p) => p.id === id);
}

export function getPersonaByPath(pathname: string): Persona | undefined {
  return PERSONAS.find((p) => pathname === p.href || pathname.startsWith(p.href + "/"));
}

/** Decoration helper for stub pages. */
export const SPARKLES_ICON = Sparkles;
