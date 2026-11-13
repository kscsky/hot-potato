// 把 daemon 二进制构建到 resources/daemon/，打包时随安装包分发。
import { execFileSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "..");
const outDir = join(repoRoot, "apps", "desktop", "resources", "daemon");
mkdirSync(outDir, { recursive: true });

const exe = process.platform === "win32" ? "hotpotato-daemon.exe" : "hotpotato-daemon";
const target = join(outDir, exe);

execFileSync("go", ["build", "-trimpath", "-o", target, "./cmd/hotpotato-daemon"], {
  cwd: join(repoRoot, "services", "daemon"),
  stdio: "inherit",
});

console.log(`[bundle-daemon] ${target}`);
