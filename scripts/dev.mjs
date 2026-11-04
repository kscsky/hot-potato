#!/usr/bin/env node
import { spawn, spawnSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const envPath = resolve(root, ".env");
const isWindows = process.platform === "win32";

if (!existsSync(envPath)) {
  console.error(
    "Missing .env. Copy .env.example to .env and fill in the required values.",
  );
  process.exit(1);
}

const fileEnv = {};
for (const rawLine of readFileSync(envPath, "utf8").split(/\r?\n/)) {
  const line = rawLine.trim();
  if (!line || line.startsWith("#")) continue;
  const eq = line.indexOf("=");
  if (eq === -1) continue;
  const key = line.slice(0, eq).trim();
  let value = line.slice(eq + 1).trim();
  if (
    (value.startsWith('"') && value.endsWith('"')) ||
    (value.startsWith("'") && value.endsWith("'"))
  ) {
    value = value.slice(1, -1);
  }
  fileEnv[key] = value;
}

const env = { ...process.env, ...fileEnv };

const required = [
  "HP_DB_PASSWORD",
  "HP_HTTP_ADDR",
  "HP_DATABASE_URL",
  "HP_SESSION_SECRET",
];
const missing = required.filter(
  (key) => !env[key] || env[key].startsWith("replace-with"),
);
if (missing.length > 0) {
  console.error(`Missing or placeholder values in .env: ${missing.join(", ")}`);
  process.exit(1);
}
if (env.HP_SESSION_SECRET.length < 32) {
  console.error("HP_SESSION_SECRET must be at least 32 characters.");
  process.exit(1);
}

const children = [];
let shuttingDown = false;

function log(message) {
  console.log(`[dev] ${message}`);
}

function runSync(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: root,
    env,
    stdio: "inherit",
    shell: isWindows,
    ...options,
  });
  return result.status === 0;
}

function killTree(child) {
  if (!child || child.exitCode !== null) return;
  if (isWindows) {
    spawnSync("taskkill", ["/pid", String(child.pid), "/T", "/F"], {
      stdio: "ignore",
    });
  } else {
    try {
      process.kill(-child.pid, "SIGTERM");
    } catch {
      child.kill("SIGTERM");
    }
  }
}

function shutdown(code = 0) {
  if (shuttingDown) return;
  shuttingDown = true;
  log("stopping API and web");
  for (const child of children) killTree(child);
  setTimeout(() => process.exit(code), 300);
}

process.on("SIGINT", () => shutdown(0));
process.on("SIGTERM", () => shutdown(0));

async function waitFor(check, label, timeoutMs = 90_000, intervalMs = 1_000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (await check()) return;
    await new Promise((resolvePromise) =>
      setTimeout(resolvePromise, intervalMs),
    );
  }
  throw new Error(`Timed out waiting for ${label}`);
}

async function dbHealthy() {
  const result = spawnSync(
    "docker",
    ["inspect", "--format", "{{.State.Health.Status}}", "hot-potato-db"],
    { cwd: root, env, encoding: "utf8", shell: isWindows },
  );
  return result.status === 0 && result.stdout.trim() === "healthy";
}

async function httpOk(url) {
  try {
    const response = await fetch(url, { signal: AbortSignal.timeout(2_000) });
    return response.ok;
  } catch {
    return false;
  }
}

function start(name, command, args, cwd) {
  log(`starting ${name}: ${command} ${args.join(" ")}`);
  const child = spawn(command, args, {
    cwd,
    env,
    stdio: "inherit",
    shell: isWindows,
    detached: !isWindows,
  });
  child.on("exit", (code, signal) => {
    if (shuttingDown) return;
    console.error(
      `[dev] ${name} exited unexpectedly (code=${code}, signal=${signal})`,
    );
    shutdown(1);
  });
  children.push(child);
  return child;
}

async function main() {
  log("ensuring database container");
  if (!runSync("docker", ["compose", "up", "-d", "db"])) {
    throw new Error("docker compose up failed. Is Docker running?");
  }
  await waitFor(dbHealthy, "database health", 120_000, 1_500);
  log("database is healthy");

  const apiBase = env.HP_HEALTH_URL || "http://127.0.0.1:8080/healthz";
  start("api", "go", ["run", "./cmd/api"], resolve(root, "services/api"));
  start("web", "pnpm", ["--filter", "web", "dev"], root);

  await waitFor(() => httpOk(apiBase), "API /healthz");
  log("API ready at " + apiBase.replace(/\/healthz$/, ""));
  await waitFor(
    () => httpOk(env.HP_WEB_HEALTH_URL || "http://localhost:3000"),
    "web",
  );
  log("web ready at http://localhost:3000");
  log("press Ctrl+C to stop");
}

main().catch((error) => {
  console.error(`[dev] ${error.message}`);
  shutdown(1);
});
