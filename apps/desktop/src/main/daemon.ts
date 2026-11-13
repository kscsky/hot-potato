import { spawn, type ChildProcess } from "child_process";
import { app } from "electron";
import { createWriteStream, existsSync } from "fs";
import { mkdir } from "fs/promises";
import { join } from "path";
import type { DaemonStatus, RepoState } from "../shared/types";
import { isLoopbackUrl, type DesktopConfig } from "./config";

const PROBE_TIMEOUT_MS = 2_000;
const PROBE_INTERVAL_MS = 3_000;

let child: ChildProcess | null = null;
let status: DaemonStatus = "stopped";
let lastError = "";
let probeTimer: NodeJS.Timeout | null = null;
let currentCfg: DesktopConfig | null = null;
const listeners = new Set<() => void>();

export function onDaemonChange(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function notify(): void {
  for (const listener of listeners) listener();
}

export function daemonBinaryPath(): string {
  const name = process.platform === "win32" ? "hotpotato-daemon.exe" : "hotpotato-daemon";
  if (app.isPackaged) return join(process.resourcesPath, "daemon", name);
  return join(app.getAppPath(), "resources", "daemon", name);
}

export function daemonState(): { status: DaemonStatus; pid: number | null; lastError: string; binaryPath: string; binaryExists: boolean } {
  const binaryPath = daemonBinaryPath();
  return { status, pid: child?.pid ?? null, lastError, binaryPath, binaryExists: existsSync(binaryPath) };
}

export function bindBaseUrl(cfg: DesktopConfig): string {
  return `http://${cfg.bindAddr}`;
}

export async function probeDaemon(cfg: DesktopConfig): Promise<boolean> {
  try {
    const res = await fetch(`${bindBaseUrl(cfg)}/api/state`, {
      signal: AbortSignal.timeout(PROBE_TIMEOUT_MS),
    });
    return res.ok;
  } catch {
    return false;
  }
}

export async function fetchRepoState(cfg: DesktopConfig): Promise<RepoState | null> {
  try {
    const res = await fetch(`${bindBaseUrl(cfg)}/api/state`, {
      signal: AbortSignal.timeout(4_000),
    });
    if (!res.ok) return null;
    const data = (await res.json()) as { bound?: RepoState["bound"]; pending?: RepoState["pending"]; server_error?: string };
    return { bound: data.bound ?? [], pending: data.pending ?? [], serverError: data.server_error ?? "" };
  } catch {
    return null;
  }
}

/** 绑定/解绑走 daemon 本地绑定服务（无 Origin 头即视为本机调用，与绑定页一致） */
export async function callBindApi(cfg: DesktopConfig, path: "bind" | "unbind", payload: Record<string, string>): Promise<{ ok: boolean; error?: string }> {
  try {
    const res = await fetch(`${bindBaseUrl(cfg)}/api/${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
      signal: AbortSignal.timeout(8_000),
    });
    if (res.ok) return { ok: true };
    const data = (await res.json().catch(() => null)) as { error?: string } | null;
    return { ok: false, error: data?.error ?? `HTTP ${res.status}` };
  } catch (err) {
    return { ok: false, error: err instanceof Error ? err.message : String(err) };
  }
}

export async function startDaemon(cfg: DesktopConfig): Promise<void> {
  if (child) return;
  const bin = daemonBinaryPath();
  if (!existsSync(bin)) {
    lastError = `找不到 daemon 可执行文件：${bin}`;
    status = "error";
    notify();
    throw new Error(lastError);
  }
  currentCfg = cfg;
  const logDir = join(app.getPath("userData"), "logs");
  await mkdir(logDir, { recursive: true });
  const logStream = createWriteStream(join(logDir, "daemon.log"), { flags: "a" });
  logStream.write(`\n===== daemon start ${new Date().toISOString()} =====\n`);

  const args = [
    "--server", cfg.serverUrl,
    "--token", cfg.runtimeToken,
    "--adapters", "auto",
    "--sandbox", cfg.sandbox,
    "--bind-addr", cfg.bindAddr,
  ];
  if (cfg.workRoot.trim()) args.push("--work-root", cfg.workRoot.trim());
  if (cfg.tlsSkipVerify || isLoopbackUrl(cfg.serverUrl)) args.push("--insecure-skip-verify");

  lastError = "";
  status = "starting";
  child = spawn(bin, args, { stdio: ["ignore", "pipe", "pipe"], windowsHide: true });
  child.stdout?.pipe(logStream);
  child.stderr?.pipe(logStream);
  child.on("error", (err) => {
    lastError = err.message;
    status = "error";
    notify();
  });
  child.on("exit", (code, signal) => {
    logStream.end(`===== daemon exit code=${code} signal=${signal} ${new Date().toISOString()} =====\n`);
    child = null;
    if (status !== "error") status = "stopped";
    if (code !== 0 && code !== null) lastError = `daemon 退出，退出码 ${code}（日志见 ${join(logDir, "daemon.log")}）`;
    notify();
  });
  notify();
  startProbing();
}

export async function stopDaemon(): Promise<void> {
  stopProbing();
  if (!child) {
    status = "stopped";
    notify();
    return;
  }
  const target = child;
  await new Promise<void>((resolve) => {
    const timer = setTimeout(() => {
      target.kill("SIGKILL");
      resolve();
    }, 5_000);
    target.once("exit", () => {
      clearTimeout(timer);
      resolve();
    });
    target.kill();
  });
}

export async function restartDaemon(cfg: DesktopConfig): Promise<void> {
  await stopDaemon();
  await startDaemon(cfg);
}

function startProbing(): void {
  stopProbing();
  probeTimer = setInterval(() => {
    if (!child) {
      stopProbing();
      return;
    }
    const cfg = currentCfg;
    if (!cfg) return;
    void probeDaemon(cfg).then((ok) => {
      const next: DaemonStatus = ok ? "running" : "starting";
      if (status !== next) {
        status = next;
        notify();
      }
    });
  }, PROBE_INTERVAL_MS);
}

function stopProbing(): void {
  if (probeTimer) {
    clearInterval(probeTimer);
    probeTimer = null;
  }
}

/** 应用退出前调用，不抛错 */
export async function shutdownDaemon(): Promise<void> {
  try {
    await stopDaemon();
  } catch {
    /* 退出阶段不再上报 */
  }
}
