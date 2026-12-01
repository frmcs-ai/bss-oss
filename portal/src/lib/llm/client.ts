import { env } from "@/lib/env";

/**
 * Server-side LLM client for the portal — one wire protocol,
 * OpenAI-compatible `/chat/completions`, which every supported provider
 * exposes (Anthropic included, via its OpenAI-compatible endpoint). The
 * default is a LOCAL model (Ollama) so the copilot works with no cloud
 * dependency and no key — right for an on-prem / air-gapped OSS. Mirrors
 * agents/lib/llm.py so the estate speaks one LLM contract.
 *
 * Pick a backend by env:
 *   PORTAL_LLM_PROVIDER = ollama(default) | openai | anthropic | grok | groq | google | custom
 *   PORTAL_LLM_MODEL    = override the model for the chosen provider
 *   PORTAL_LLM_BASE_URL = point 'custom' at any local OpenAI-compat server
 *   PORTAL_LLM_API_KEY  = key (cloud providers); local needs none
 *   PORTAL_LLM=0        = force-disable (copilot falls back to deterministic)
 */

interface Preset {
  baseUrl: string;
  model: string;
  keyEnv?: string;
  local?: boolean;
}

const OLLAMA: Preset = { baseUrl: "http://127.0.0.1:11434/v1", model: "llama3.2", local: true };

const PRESETS: Record<string, Preset> = {
  ollama: OLLAMA,
  openai: { baseUrl: "https://api.openai.com/v1", model: "gpt-4o-mini", keyEnv: "OPENAI_API_KEY" },
  anthropic: {
    baseUrl: "https://api.anthropic.com/v1",
    model: "claude-opus-4-8",
    keyEnv: "ANTHROPIC_API_KEY",
  },
  grok: { baseUrl: "https://api.x.ai/v1", model: "grok-2-latest", keyEnv: "XAI_API_KEY" },
  groq: {
    baseUrl: "https://api.groq.com/openai/v1",
    model: "llama-3.3-70b-versatile",
    keyEnv: "GROQ_API_KEY",
  },
  google: {
    baseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
    model: "gemini-2.0-flash",
    keyEnv: "GOOGLE_API_KEY",
  },
  custom: { baseUrl: "", model: "local-model", local: true },
};

export interface LlmConfig {
  provider: string;
  baseUrl: string;
  model: string;
  apiKey?: string;
  local: boolean;
}

/** Resolve the active LLM configuration from env (Ollama default). */
export function llmConfig(): LlmConfig {
  const provider = (env.PORTAL_LLM_PROVIDER || "ollama").toLowerCase();
  const preset: Preset = PRESETS[provider] ?? OLLAMA;
  const baseUrl = env.PORTAL_LLM_BASE_URL || preset.baseUrl;
  const model = env.PORTAL_LLM_MODEL || preset.model;
  const apiKey = env.PORTAL_LLM_API_KEY || (preset.keyEnv ? process.env[preset.keyEnv] : undefined);
  return { provider, baseUrl, model, apiKey, local: !!preset.local };
}

/** Is the LLM usable? Disabled by flag, or local unreachable, or cloud w/o key. */
export async function llmAvailable(): Promise<boolean> {
  if (env.PORTAL_LLM === "0") return false;
  const cfg = llmConfig();
  if (!cfg.baseUrl) return false;
  if (cfg.local) {
    // Probe the local server briefly; unreachable → degrade gracefully.
    try {
      const ctrl = new AbortController();
      const t = setTimeout(() => ctrl.abort(), 800);
      const res = await fetch(cfg.baseUrl.replace(/\/v1$/, "") + "/api/tags", {
        signal: ctrl.signal,
        cache: "no-store",
      }).catch(() => null);
      clearTimeout(t);
      return !!res && res.ok;
    } catch {
      return false;
    }
  }
  return !!cfg.apiKey;
}

export interface ChatMessage {
  role: "system" | "user" | "assistant";
  content: string;
}

/**
 * One-shot chat completion. `json` requests a JSON object back (the
 * copilot uses this to get a structured proposal). Throws on transport
 * or non-2xx — callers degrade to deterministic on error.
 */
export async function chat(
  messages: ChatMessage[],
  opts?: { json?: boolean; temperature?: number; maxTokens?: number },
): Promise<string> {
  const cfg = llmConfig();
  if (!cfg.baseUrl) throw new Error("no LLM base URL configured");

  const body: Record<string, unknown> = {
    model: cfg.model,
    messages,
    temperature: opts?.temperature ?? 0.1,
    stream: false,
  };
  if (opts?.maxTokens) body.max_tokens = opts.maxTokens;
  if (opts?.json) body.response_format = { type: "json_object" };

  const ctrl = new AbortController();
  // 90s: a local CPU model (Ollama) can take ~30–40s on a cold start (loading
  // the weights into RAM) before it streams — cloud providers finish far sooner.
  const t = setTimeout(() => ctrl.abort(), 90_000);
  try {
    const res = await fetch(cfg.baseUrl.replace(/\/$/, "") + "/chat/completions", {
      method: "POST",
      headers: {
        "content-type": "application/json",
        ...(cfg.apiKey ? { authorization: `Bearer ${cfg.apiKey}` } : {}),
      },
      body: JSON.stringify(body),
      signal: ctrl.signal,
      cache: "no-store",
    });
    if (!res.ok) {
      throw new Error(`LLM ${cfg.provider} returned ${res.status}: ${(await res.text()).slice(0, 200)}`);
    }
    const data = (await res.json()) as { choices?: { message?: { content?: string } }[] };
    const content = data.choices?.[0]?.message?.content;
    if (!content) throw new Error("LLM returned no content");
    return content;
  } finally {
    clearTimeout(t);
  }
}

/** Human-readable backend label for the UI. */
export function llmLabel(): string {
  const cfg = llmConfig();
  return `${cfg.provider}:${cfg.model}${cfg.local ? " (local)" : ""}`;
}
