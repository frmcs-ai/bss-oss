"use client";

import { useEffect, useRef, useState } from "react";
import { PageHeader } from "@/components/common/page-header";
import {
  BANNER,
  COMMANDS,
  commonPrefix,
  complete,
  tokenize,
  type CmdCtx,
  type OutLine,
  type Tone,
} from "@/lib/cli/commands";

const PROMPT = "mmt-oss";

const toneClass: Record<Tone, string> = {
  ok: "text-emerald-400",
  err: "text-red-400",
  muted: "text-zinc-500",
  head: "text-cyan-400 font-semibold",
  warn: "text-amber-400",
  accent: "text-violet-400",
};

interface Row {
  kind: "in" | "out";
  line: OutLine;
}

export default function Page() {
  const [rows, setRows] = useState<Row[]>(() => [
    ...BANNER.map((t): Row => ({ kind: "out", line: { text: t, tone: "muted" } })),
  ]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [history, setHistory] = useState<string[]>([]);
  const [hIdx, setHIdx] = useState<number>(-1);
  const ctxRef = useRef<CmdCtx>({ state: {} });
  const endRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [rows]);

  const push = (lines: OutLine[]) => setRows((r) => [...r, ...lines.map((line): Row => ({ kind: "out", line }))]);

  async function execute(raw: string) {
    const line = raw.trim();
    setRows((r) => [...r, { kind: "in", line: { text: line } }]);
    if (!line) return;
    setHistory((h) => [...h, line]);
    setHIdx(-1);

    const [name, ...args] = tokenize(line);

    if (name === "help") {
      push([
        { text: "commands (drive the same live BSS/OSS APIs as the GUI):", tone: "head" },
        ...COMMANDS.map((c) => ({ text: `  ${c.name.padEnd(8)} ${c.help}` })),
        { text: "  help     this list · clear · whoami · open <path>" },
        { text: "usage of a command: <cmd> with no/invalid args prints its usage.", tone: "muted" },
        { text: "Tab completes commands / subcommands / NRM classes; ↑/↓ history.", tone: "muted" },
      ]);
      return;
    }
    if (name === "clear") {
      setRows([]);
      return;
    }
    if (name === "whoami") {
      const s = await (await fetch("/api/health").catch(() => null))?.json?.().catch(() => null);
      push([{ text: `operator @ mmt-bss-oss  ${s ? "(portal up)" : ""}`, tone: "ok" }]);
      return;
    }
    if (name === "open") {
      if (args[0]) window.open(args[0].startsWith("/") ? args[0] : "/" + args[0], "_blank");
      push([{ text: `opened ${args[0] ?? ""}`, tone: "muted" }]);
      return;
    }

    const cmd = COMMANDS.find((c) => c.name === name);
    if (!cmd) {
      push([{ text: `unknown command: ${name} — try \`help\``, tone: "err" }]);
      return;
    }
    setBusy(true);
    try {
      const out = await cmd.run(args, ctxRef.current);
      push(out);
    } catch (e) {
      push([{ text: (e as Error).message, tone: "err" }]);
    } finally {
      setBusy(false);
    }
  }

  function onKey(e: React.KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Tab") {
      e.preventDefault();
      const { candidates, token } = complete(input);
      if (candidates.length === 0) return;
      if (candidates.length === 1) {
        // complete the single match + a trailing space
        setInput(input.slice(0, input.length - token.length) + candidates[0] + " ");
      } else {
        const cp = commonPrefix(candidates);
        if (cp.length > token.length) {
          setInput(input.slice(0, input.length - token.length) + cp);
        } else {
          // list the options, like a real shell
          setRows((r) => [
            ...r,
            { kind: "in", line: { text: input } },
            { kind: "out", line: { text: candidates.join("   "), tone: "muted" } },
          ]);
        }
      }
      return;
    }
    if (e.key === "Enter" && !busy) {
      const v = input;
      setInput("");
      void execute(v);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      if (!history.length) return;
      const i = hIdx < 0 ? history.length - 1 : Math.max(0, hIdx - 1);
      setHIdx(i);
      setInput(history[i] ?? "");
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      if (hIdx < 0) return;
      const i = hIdx + 1;
      if (i >= history.length) {
        setHIdx(-1);
        setInput("");
      } else {
        setHIdx(i);
        setInput(history[i] ?? "");
      }
    }
  }

  return (
    <div className="space-y-4">
      <PageHeader
        title="Console"
        subtitle="A CLI over the live BSS/OSS APIs — provision, configure, intent, assure, all by typing. Same routes, same RBAC, same audit as the GUI."
      />
      <div
        className="rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[13px] leading-relaxed text-zinc-200 shadow-inner"
        onClick={() => inputRef.current?.focus()}
        style={{ minHeight: "60vh" }}
      >
        <div className="max-h-[62vh] overflow-y-auto">
          {rows.map((r, i) =>
            r.kind === "in" ? (
              <div key={i} className="whitespace-pre-wrap">
                <span className="text-emerald-500">{PROMPT}</span>
                <span className="text-zinc-500"> ❯ </span>
                <span>{r.line.text}</span>
              </div>
            ) : (
              <div key={i} className={"whitespace-pre-wrap " + (r.line.tone ? toneClass[r.line.tone] : "")}>
                {r.line.text}
              </div>
            ),
          )}
          <div className="flex items-center">
            <span className="text-emerald-500">{PROMPT}</span>
            <span className="text-zinc-500"> ❯ </span>
            <input
              ref={inputRef}
              autoFocus
              spellCheck={false}
              autoComplete="off"
              className="flex-1 border-0 bg-transparent p-0 font-mono text-[13px] text-zinc-100 outline-none focus:ring-0"
              value={input}
              disabled={busy}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={onKey}
            />
            {busy ? <span className="animate-pulse text-zinc-500">…</span> : null}
          </div>
          <div ref={endRef} />
        </div>
      </div>
      <p className="text-xs text-muted-foreground">
        Try: <code>sub provision imsi-001011234560007 plmn=00101</code> ·{" "}
        <code>nf classes</code> · <code>intent propose &quot;20ms latency, 99.99% availability on FRMCS slice&quot;</code>{" "}
        · <code>intent apply</code> · <code>deploy list</code> · <code>event tail</code>. Press{" "}
        <kbd className="rounded border px-1">Tab</kbd> to complete.
      </p>
    </div>
  );
}
