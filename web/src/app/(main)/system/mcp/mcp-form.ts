// 仮置き（RFC 0006 第 3 段階）：テストを先に入れて失敗を確かめるため、いまの画面の送り方をそのまま移しただけの形。
import type { MCPServer } from "@/lib/types";

export type Transport = "stdio" | "http" | "sse";
export type FormState = {
  name: string;
  transport: Transport;
  command: string;
  args: string;
  url: string;
  env: string;
  insecure: boolean;
};

export function parseEnv(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of text.split("\n")) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const idx = trimmed.indexOf("=");
    if (idx > 0) {
      const key = trimmed.slice(0, idx).trim();
      if (key) out[key] = trimmed.slice(idx + 1).trim();
    }
  }
  return out;
}

export function envToText(env: Record<string, string> | undefined): string {
  return Object.entries(env ?? {})
    .map(([k, v]) => `${k}=${v}`)
    .join("\n");
}

export function formFromServer(s: MCPServer): FormState {
  return {
    name: s.name,
    transport: s.transport,
    command: s.command ?? "",
    args: (s.args ?? []).join(" "),
    url: s.url ?? "",
    env: envToText(s.env),
    insecure: s.insecure ?? false,
  };
}

export function serverPayload(form: FormState, editing: MCPServer | null): Partial<MCPServer> {
  const base =
    form.transport !== "stdio"
      ? { transport: form.transport, url: form.url.trim(), command: "", args: [] as string[], env: parseEnv(form.env), insecure: form.insecure }
      : {
          transport: "stdio" as const,
          command: form.command.trim(),
          args: form.args.trim() ? form.args.trim().split(/\s+/) : [],
          env: parseEnv(form.env),
          insecure: false,
        };
  return { ...(editing ? { id: editing.id } : {}), name: form.name.trim(), enabled: editing ? editing.enabled : true, ...base };
}

export function togglePayload(s: MCPServer): Partial<MCPServer> {
  return { ...s, enabled: !s.enabled };
}
