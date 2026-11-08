import { spawnSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const daemonDir = resolve(root, "../../services/daemon");
const exe = process.platform === "win32" ? "hotpotato-daemon.exe" : "hotpotato-daemon";
const output = join(root, "resources", "daemon", exe);
mkdirSync(dirname(output), { recursive: true });

const result = spawnSync("go", ["build", "-o", output, "./cmd/hotpotato-daemon"], {
  cwd: daemonDir,
  stdio: "inherit",
  shell: process.platform === "win32",
});
if (result.status !== 0) {
  console.error("daemon build failed");
  process.exit(result.status ?? 1);
}
console.log(`built ${output}`);
