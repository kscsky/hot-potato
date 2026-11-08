"use strict";

const { spawn, spawnSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");
const { loadToken } = require("./secrets.cjs");

const MAX_LOG_LINES = 800;

class DaemonManager {
  constructor({ apiUrl, userData, onLog, onState }) {
    this.apiUrl = apiUrl;
    this.userData = userData;
    this.onLog = onLog || (() => {});
    this.onState = onState || (() => {});
    this.child = null;
    this.startedAt = null;
    this.lines = [];
  }

  resolveBinary(appRoot, resourcesPath) {
    if (process.env.HP_DAEMON_BIN) return process.env.HP_DAEMON_BIN;
    const exe = process.platform === "win32" ? "hotpotato-daemon.exe" : "hotpotato-daemon";
    const packaged = path.join(resourcesPath || "", "daemon", exe);
    if (fs.existsSync(packaged)) return packaged;
    return exe;
  }

  binary(appRoot, resourcesPath) {
    this.appRoot = appRoot;
    this.resourcesPath = resourcesPath;
    return this.resolveBinary(appRoot, resourcesPath);
  }

  status() {
    const running = Boolean(this.child && this.child.exitCode === null);
    return {
      running,
      pid: running ? this.child.pid : null,
      startedAt: running ? this.startedAt : null,
      binary: this.binaryPath || null,
    };
  }

  logs(limit = 200) {
    return this.lines.slice(-Math.max(1, Math.min(limit, MAX_LOG_LINES)));
  }

  append(line, token) {
    let value = String(line);
    if (token) value = value.split(token).join("[REDACTED:runtime_token]");
    this.lines.push(value);
    if (this.lines.length > MAX_LOG_LINES) this.lines.splice(0, this.lines.length - MAX_LOG_LINES);
    this.onLog(value);
  }

  start(binary, workRoot) {
    if (this.child && this.child.exitCode === null) {
      return this.status();
    }
    const token = loadToken();
    if (!token) throw new Error("还没有保存 Runtime token。");
    this.binaryPath = binary;
    const roots = workRoot || path.join(this.userData, "daemon-work");
    fs.mkdirSync(roots, { recursive: true });
    const args = [
      "--server", this.apiUrl,
      "--adapters", process.env.HP_DESKTOP_ADAPTERS || '{"claude":{"cli":"claude","args":["-p"]}}',
      "--work-root", roots,
      "--instance-id", "desktop-" + process.pid,
    ];
    if (process.env.HP_DESKTOP_SANDBOX === "container") {
      args.push("--sandbox", "container");
      if (process.env.HP_DESKTOP_SANDBOX_IMAGES) {
        args.push("--sandbox-images", process.env.HP_DESKTOP_SANDBOX_IMAGES);
      }
    }
    const child = spawn(binary, args, {
      windowsHide: true,
      stdio: ["ignore", "pipe", "pipe"],
      env: {
        ...process.env,
        HP_RUNTIME_TOKEN: token,
        HP_DAEMON_WORK_ROOT: roots,
      },
    });
    this.child = child;
    this.startedAt = new Date().toISOString();
    this.append(`[desktop] daemon started pid=${child.pid}`, token);
    const collect = (chunk) => {
      for (const line of String(chunk).split(/\r?\n/)) {
        if (line.trim() !== "") this.append(line, token);
      }
    };
    child.stdout.on("data", collect);
    child.stderr.on("data", collect);
    child.on("exit", (code, signal) => {
      this.append(`[desktop] daemon exited code=${code} signal=${signal || ""}`, token);
      this.child = null;
      this.startedAt = null;
      this.onState(this.status());
    });
    this.onState(this.status());
    return this.status();
  }

  stop() {
    const child = this.child;
    if (!child || child.exitCode !== null) {
      this.child = null;
      return this.status();
    }
    if (process.platform === "win32") {
      spawnSync("taskkill", ["/pid", String(child.pid), "/T", "/F"], { stdio: "ignore" });
    } else {
      child.kill("SIGTERM");
    }
    this.child = null;
    this.startedAt = null;
    this.onState(this.status());
    return this.status();
  }
}

module.exports = { DaemonManager };
