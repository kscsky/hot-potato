import { app } from "electron";
import { mkdir, readFile, writeFile } from "fs/promises";
import { dirname, join } from "path";
import type { SandboxMode } from "../shared/types";

export interface DesktopConfig {
  /** web 地址，同时作为 daemon --server（nginx 把 /api 代理到同一入口） */
  serverUrl: string;
  runtimeToken: string;
  sandbox: SandboxMode;
  /** 空 = 用 daemon 自己的默认（~/.hotpotato/runs） */
  workRoot: string;
  /** 启动客户端时自动拉起 daemon */
  autoStart: boolean;
  bindAddr: string;
  /** 跳过服务端 TLS 证书校验（自签名部署）。localhost 地址无论此项都跳过 */
  tlsSkipVerify: boolean;
}

export const DEFAULT_CONFIG: DesktopConfig = {
  serverUrl: "https://localhost:18443",
  runtimeToken: "",
  sandbox: "none",
  workRoot: "",
  autoStart: true,
  bindAddr: "127.0.0.1:18765",
  tlsSkipVerify: false,
};

let cached: DesktopConfig | null = null;

function configPath(): string {
  return join(app.getPath("userData"), "desktop-config.json");
}

export async function loadConfig(): Promise<DesktopConfig> {
  try {
    const raw = await readFile(configPath(), "utf-8");
    const parsed = JSON.parse(raw) as Partial<DesktopConfig>;
    cached = { ...DEFAULT_CONFIG, ...parsed, runtimeToken: parsed.runtimeToken ?? "" };
  } catch {
    cached = { ...DEFAULT_CONFIG };
  }
  cached.serverUrl = normalizeServerUrl(cached.serverUrl) || DEFAULT_CONFIG.serverUrl;
  return cached;
}

export async function saveConfig(patch: Partial<DesktopConfig>): Promise<DesktopConfig> {
  const base = cached ?? { ...DEFAULT_CONFIG };
  cached = { ...base, ...patch };
  cached.serverUrl = normalizeServerUrl(cached.serverUrl) || DEFAULT_CONFIG.serverUrl;
  await mkdir(dirname(configPath()), { recursive: true });
  await writeFile(configPath(), JSON.stringify(cached, null, 2), "utf-8");
  return cached;
}

export function currentConfig(): DesktopConfig {
  return cached ?? { ...DEFAULT_CONFIG };
}

export function isConfigured(cfg: DesktopConfig): boolean {
  return cfg.runtimeToken.trim() !== "" && cfg.serverUrl.trim() !== "";
}

export function normalizeServerUrl(input: string): string {
  const trimmed = input.trim().replace(/\/+$/, "");
  if (!trimmed) return "";
  if (/^https?:\/\//i.test(trimmed)) return trimmed;
  return `https://${trimmed}`;
}

export function isLoopbackUrl(url: string): boolean {
  try {
    const host = new URL(url).hostname;
    return host === "localhost" || host === "127.0.0.1" || host === "[::1]";
  } catch {
    return false;
  }
}
