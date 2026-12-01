/**
 * mmt-oss CLI — a thin, fun command layer over the SAME portal API
 * routes the GUI uses. Everything is grounded: each command is one (or
 * a few) fetch calls to /api/*, so the CLI can do exactly what the GUI
 * can (provision, configure, intent, assure) and nothing it can't. All
 * writes hit the same RBAC-gated, audited routes.
 */

export type Tone = "ok" | "err" | "muted" | "head" | "warn" | "accent";
export interface OutLine {
  text: string;
  tone?: Tone;
}
export interface CmdCtx {
  /** cross-command scratch (e.g. last copilot proposal for `intent apply`). */
  state: Record<string, unknown>;
}
export interface Cmd {
  name: string;
  usage: string;
  help: string;
  run(args: string[], ctx: CmdCtx): Promise<OutLine[]>;
}

const L = (text: string, tone?: Tone): OutLine => ({ text, tone });

async function api<T>(path: string, init?: RequestInit): Promise<{ ok: boolean; status: number; body: T }> {
  const res = await fetch(path, {
    ...init,
    headers: { accept: "application/json", ...(init?.headers ?? {}) },
  });
  const body = (await res.json().catch(() => ({}))) as T;
  return { ok: res.ok, status: res.status, body };
}

/** Parse `key=value` tokens (values may be quoted upstream by the tokenizer). */
function kv(args: string[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const a of args) {
    const i = a.indexOf("=");
    if (i > 0) out[a.slice(0, i)] = a.slice(i + 1);
  }
  return out;
}

function ok(...lines: string[]): OutLine[] {
  return lines.map((l) => L(l, "ok"));
}
function err(msg: string): OutLine[] {
  return [L(msg, "err")];
}

// ── subscribers (TMF664 → Nudr) ─────────────────────────────────────
const subCmd: Cmd = {
  name: "sub",
  usage: "sub list | sub provision <supi> plmn=<mccmnc> slice=<sst>:<sd> dnn=<dnn> [k=<32hex>] [opc=<32hex>]",
  help: "Provision / list subscribers via the OSS provisioning path (TMF664 → UDR Nudr).",
  async run(args) {
    const [sub, ...rest] = args;
    if (sub === "list") {
      const { ok: o, body } = await api<{ activations?: { ueId: string; state: string; id: string }[] }>(
        "/api/provisioning",
      );
      if (!o) return err("provisioning API error");
      const rows = body.activations ?? [];
      if (!rows.length) return [L("no activations yet", "muted")];
      return [L("SUPI                       STATE       RF", "head"), ...rows.map((r) => L(`${r.ueId.padEnd(26)} ${r.state.padEnd(11)} ${r.id}`))];
    }
    if (sub === "provision") {
      const supi = rest[0];
      if (!supi) return err("usage: " + subCmd.usage);
      const o = kv(rest.slice(1));
      const [sst, sd] = (o.slice ?? "1:000001").split(":");
      const body = {
        supi,
        plmn: o.plmn ?? "00101",
        allowedNssai: [{ sst: Number(sst), sd: sd || undefined, default: true }],
        sessions: [{ sst: Number(sst), sd: sd || undefined, dnn: o.dnn ?? "internet", fiveQi: 9, arpPriority: 8 }],
        ...(o.k ? { auth: { authenticationMethod: "5G_AKA", k: o.k, opc: o.opc } } : {}),
      };
      const res = await api<{ rf?: { id: string }; error?: string }>("/api/provisioning", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(body),
      });
      if (!res.ok) return err(res.body.error ?? `HTTP ${res.status}`);
      return ok(`provisioned ${supi} → UDR`, `resourceFunction ${res.body.rf?.id}`);
    }
    return err("usage: " + subCmd.usage);
  },
};

// ── NF + slice config (TS 28.541 over Provisioning MnS) ─────────────
const nfCmd: Cmd = {
  name: "nf",
  usage: "nf classes | nf list <Class> | nf get <Class> <id> | nf create <Class> <id> key=val... | nf delete <Class> <id>",
  help: "Manage 5GC NF functions & slices as TS 28.541 managed objects (Provisioning MnS).",
  async run(args) {
    const [sub, cls, id, ...rest] = args;
    if (sub === "classes") {
      const { body } = await api<{ counts?: { className: string; count: number }[] }>("/api/config/nrm");
      const c = body.counts ?? [];
      return [L("CLASS                        INSTANCES", "head"), ...c.map((x) => L(`${x.className.padEnd(28)} ${x.count < 0 ? "?" : x.count}`))];
    }
    if (sub === "list") {
      if (!cls) return err("usage: nf list <Class>");
      const { ok: o, body } = await api<{ mois?: { id: string; updated: string }[]; error?: string }>(
        `/api/config/nrm/${encodeURIComponent(cls)}`,
      );
      if (!o) return err(body.error ?? "error");
      const rows = body.mois ?? [];
      if (!rows.length) return [L(`no ${cls} instances`, "muted")];
      return [L("ID", "head"), ...rows.map((r) => L(r.id))];
    }
    if (sub === "get") {
      if (!cls || !id) return err("usage: nf get <Class> <id>");
      const { ok: o, body } = await api<{ mois?: { id: string; attributes: unknown }[]; error?: string }>(
        `/api/config/nrm/${encodeURIComponent(cls)}`,
      );
      if (!o) return err(body.error ?? "error");
      const m = (body.mois ?? []).find((x) => x.id === id);
      if (!m) return err(`${cls}/${id} not found`);
      return JSON.stringify(m.attributes, null, 2).split("\n").map((l) => L(l));
    }
    if (sub === "create") {
      if (!cls || !id) return err("usage: nf create <Class> <id> key=val...");
      const raw = kv(rest);
      const attributes: Record<string, unknown> = {};
      for (const [k, v] of Object.entries(raw)) attributes[k] = coerce(v);
      const res = await api<{ error?: string }>(`/api/config/nrm/${encodeURIComponent(cls)}`, {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ id, attributes }),
      });
      if (!res.ok) return err(res.body.error ?? `HTTP ${res.status}`);
      return ok(`${cls}/${id} written to the MnS`);
    }
    if (sub === "delete") {
      if (!cls || !id) return err("usage: nf delete <Class> <id>");
      const res = await api<{ error?: string }>(
        `/api/config/nrm/${encodeURIComponent(cls)}?id=${encodeURIComponent(id)}`,
        { method: "DELETE" },
      );
      if (!res.ok) return err(res.body.error ?? `HTTP ${res.status}`);
      return ok(`${cls}/${id} deleted`);
    }
    return err("usage: " + nfCmd.usage);
  },
};

// ── intent (TS 28.312) + copilot + remediation ──────────────────────
const intentCmd: Cmd = {
  name: "intent",
  usage: 'intent list | intent propose "<goal>" | intent apply | intent remediate <id> <expId>=<sample>...',
  help: "Intent lifecycle + the AI copilot (NL→intent) and L3 remediation advisor.",
  async run(args, ctx) {
    const [sub, ...rest] = args;
    if (sub === "list") {
      const { body } = await api<{ intents?: { id: string; name?: string; state: string }[] }>("/api/intent");
      const rows = body.intents ?? [];
      if (!rows.length) return [L("no intents", "muted")];
      return [L("ID                              STATE       NAME", "head"), ...rows.map((r) => L(`${r.id.padEnd(31)} ${r.state.padEnd(11)} ${r.name ?? ""}`))];
    }
    if (sub === "propose") {
      const goal = rest.join(" ").replace(/^["']|["']$/g, "");
      if (!goal) return err('usage: intent propose "<goal>"');
      const res = await api<{ proposal?: { intentName: string; expectations: unknown[]; grounded: boolean; provider: string; warnings: string[] }; error?: string }>(
        "/api/intent/copilot",
        { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ goal }) },
      );
      if (!res.ok) return err(res.body.error ?? "error");
      const p = res.body.proposal!;
      ctx.state.proposal = p;
      const lines: OutLine[] = [
        L(`proposed "${p.intentName}"  [${p.grounded ? "LLM" : "rule-based"} · ${p.provider}]`, "accent"),
      ];
      p.expectations.forEach((e) => lines.push(L("  " + JSON.stringify(e))));
      p.warnings.forEach((w) => lines.push(L("  ! " + w, "warn")));
      lines.push(L("run `intent apply` to commit to intent-oss", "muted"));
      return lines;
    }
    if (sub === "apply") {
      const p = ctx.state.proposal as { intentName: string; expectations: unknown[] } | undefined;
      if (!p) return err("nothing proposed — run `intent propose \"<goal>\"` first");
      const res = await api<{ intent?: { id: string; state: string }; error?: string }>("/api/intent", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ name: p.intentName, intentExpectation: p.expectations }),
      });
      if (!res.ok) return err(res.body.error ?? "error");
      return ok(`applied → ${res.body.intent?.id} (${res.body.intent?.state})`);
    }
    if (sub === "remediate") {
      const id = rest[0];
      if (!id) return err("usage: intent remediate <id> <expId>=<sample>...");
      const observed: Record<string, number> = {};
      for (const [k, v] of Object.entries(kv(rest.slice(1)))) observed[k] = Number(v);
      const res = await api<{ proposal?: { summary: string; actions: { className: string; attribute: string; proposed: unknown; rationale: string }[] }; error?: string }>(
        "/api/intent/remediation",
        { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ intentId: id, observed }) },
      );
      if (!res.ok) return err(res.body.error ?? "error");
      const p = res.body.proposal!;
      const lines = [L(p.summary, "accent")];
      p.actions.forEach((a) => lines.push(L(`  ${a.className}.${a.attribute} → ${JSON.stringify(a.proposed)}  (${a.rationale})`)));
      return lines.length > 1 ? lines : [L(p.summary, "ok")];
    }
    return err("usage: " + intentCmd.usage);
  },
};

// ── alarms (Fault MnS) + deployments (nfvo) ─────────────────────────
const alarmCmd: Cmd = {
  name: "alarm",
  usage: "alarm list",
  help: "List active alarms (3GPP Fault MnS).",
  async run() {
    const { body } = await api<{ alarms?: { perceivedSeverity: string; probableCause: string; objectInstance: string }[]; error?: string }>("/api/alarms");
    const rows = body.alarms ?? [];
    if (!rows.length) return [L("no active alarms", "muted")];
    return [L("SEVERITY    OBJECT                CAUSE", "head"), ...rows.map((r) => L(`${r.perceivedSeverity.padEnd(11)} ${(r.objectInstance ?? "").padEnd(21)} ${r.probableCause}`))];
  },
};

const deployCmd: Cmd = {
  name: "deploy",
  usage: "deploy list",
  help: "List live NF deployments (nfvo-adapter → Kubernetes).",
  async run() {
    const { ok: o, body } = await api<{ nfs?: { name: string; nfType: string; ready: number; desired: number; healthStatus: string }[]; error?: string }>("/api/nf-deployments");
    if (!o) return err(body.error ?? "nfvo-adapter unreachable");
    const rows = body.nfs ?? [];
    if (!rows.length) return [L("no NFs", "muted")];
    return [L("NF                 TYPE        READY   HEALTH", "head"), ...rows.map((r) => L(`${r.name.padEnd(18)} ${(r.nfType ?? "").padEnd(11)} ${r.ready}/${r.desired}     ${r.healthStatus}`))];
  },
};

// ── events (TMF688 spine / audit) ───────────────────────────────────
const eventCmd: Cmd = {
  name: "event",
  usage: "event tail [n]",
  help: "Tail the TMF688 event hub — the audit spine for every provisioning/config/intent action.",
  async run(args) {
    const [sub, n] = args;
    if (sub !== "tail") return err("usage: " + eventCmd.usage);
    const limit = n && /^\d+$/.test(n) ? n : "20";
    const { ok: o, body } = await api<{ events?: EventRec[]; error?: string }>(`/api/events?limit=${limit}`);
    if (!o) return err(body.error ?? "event hub unreachable");
    const evs = body.events ?? [];
    if (!evs.length) return [L("no events yet", "muted")];
    return [
      L("TIME      TYPE                            DETAIL", "head"),
      ...evs.map((e) => {
        const t = (e.eventTime ?? "").slice(11, 19) || "--------";
        const detail = eventDetail(e);
        return L(`${t}  ${(e.eventType ?? "?").padEnd(31)} ${detail}`);
      }),
    ];
  },
};

interface EventRec {
  eventTime?: string;
  eventType?: string;
  event?: { action?: string; target?: { id?: string }; id?: string } & Record<string, unknown>;
}

function eventDetail(e: EventRec): string {
  const ev = e.event ?? {};
  if (ev.action) return `${ev.action} ${ev.target?.id ?? ""}`.trim();
  if (typeof ev.id === "string") return ev.id;
  const supi = (ev as { supi?: string }).supi;
  if (supi) return supi;
  const rf = (ev as { resourceFunction?: { id?: string } }).resourceFunction;
  if (rf?.id) return rf.id;
  return "";
}

function coerce(v: string): unknown {
  if (v === "true") return true;
  if (v === "false") return false;
  if (/^-?\d+(\.\d+)?$/.test(v)) return Number(v);
  if ((v.startsWith("[") || v.startsWith("{"))) {
    try {
      return JSON.parse(v);
    } catch {
      /* keep string */
    }
  }
  return v;
}

export const COMMANDS: Cmd[] = [subCmd, nfCmd, intentCmd, alarmCmd, deployCmd, eventCmd];

/** Built-ins the terminal handles itself (for help + completion). */
export const BUILTINS = ["help", "clear", "whoami", "open"];

/** Second-token subcommands per command, for tab-completion. */
const SUBCOMMANDS: Record<string, string[]> = {
  sub: ["list", "provision"],
  nf: ["classes", "list", "get", "create", "delete"],
  intent: ["list", "propose", "apply", "remediate"],
  alarm: ["list"],
  deploy: ["list"],
  event: ["tail"],
};

/** TS 28.541 class names for `nf <sub> <Class>` completion (kept in sync
 *  with lib/nrm/schema.ts — the common ones people type). */
const NRM_CLASSES = [
  "AMFFunction",
  "SMFFunction",
  "UPFFunction",
  "AUSFFunction",
  "UDMFunction",
  "PCFFunction",
  "NSSFFunction",
  "NRFFunction",
  "NetworkSlice",
  "NetworkSliceSubnet",
  "ManagedElement",
];

/**
 * Tab-completion. Returns candidates for the LAST token of `line`
 * (whether or not it's finished). The caller completes the shared
 * prefix or lists the options.
 */
export function complete(line: string): { candidates: string[]; token: string } {
  const endsWithSpace = /\s$/.test(line);
  const toks = tokenize(line);
  const idx = endsWithSpace ? toks.length : toks.length - 1;
  const token = endsWithSpace ? "" : (toks[toks.length - 1] ?? "");

  let pool: string[] = [];
  if (idx <= 0) {
    pool = [...COMMANDS.map((c) => c.name), ...BUILTINS];
  } else if (idx === 1) {
    pool = (toks[0] && SUBCOMMANDS[toks[0]]) || [];
  } else if (idx === 2 && toks[0] === "nf") {
    pool = NRM_CLASSES; // nf <sub> <Class>
  }
  const candidates = pool.filter((c) => c.startsWith(token)).sort();
  return { candidates, token };
}

/** Longest common prefix of a set of strings (for tab-completion). */
export function commonPrefix(xs: string[]): string {
  if (!xs.length) return "";
  let p = xs[0]!;
  for (const s of xs) {
    while (!s.startsWith(p)) p = p.slice(0, -1);
    if (!p) break;
  }
  return p;
}

export const BANNER: string[] = [
  "mmt-oss — BSS/OSS command line",
  "the same live APIs the GUI uses (TMF + 3GPP SA5). type `help`.",
];

/** Tokenize respecting simple double/single quotes. */
export function tokenize(line: string): string[] {
  const out: string[] = [];
  const re = /"([^"]*)"|'([^']*)'|(\S+)/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(line)) !== null) out.push(m[1] ?? m[2] ?? m[3] ?? "");
  return out;
}
