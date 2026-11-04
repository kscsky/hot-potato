#!/usr/bin/env node
import { spawn } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const envPath = resolve(root, ".env");
const isWindows = process.platform === "win32";

const env = { ...process.env };
if (existsSync(envPath)) {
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
    if (!(key in env)) env[key] = value;
  }
}

if (!env.HP_DATABASE_URL) {
  console.error(
    "HP_DATABASE_URL is required (set it in the environment or .env)",
  );
  process.exit(1);
}

const child = spawn(
  isWindows ? "go.exe" : "go",
  ["run", "./cmd/seed", ...process.argv.slice(2)],
  {
    cwd: resolve(root, "services/api"),
    env,
    stdio: "inherit",
  },
);

child.on("exit", (code) => process.exit(code ?? 1));
